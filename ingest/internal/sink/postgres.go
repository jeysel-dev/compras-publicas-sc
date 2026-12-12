package sink

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/normalizer"
)

// PostgresConfig reúne os parâmetros de conexão com o PostgreSQL.
type PostgresConfig struct {
	Host     string
	Port     string
	DBName   string
	User     string
	Password string
}

// PostgresConfigFromEnv lê POSTGRES_* do ambiente usando os mesmos padrões de dbt/profiles.yml.
func PostgresConfigFromEnv() PostgresConfig {
	return PostgresConfig{
		Host:     envOrDefault("POSTGRES_HOST", "localhost"),
		Port:     envOrDefault("POSTGRES_PORT", "5432"),
		DBName:   envOrDefault("POSTGRES_DB", "compras_publicas"),
		User:     envOrDefault("POSTGRES_USER", "cp_user"),
		Password: envOrDefault("POSTGRES_PASSWORD", "cp_pass"),
	}
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// DSN constrói a connection string PostgreSQL escapando credenciais.
func (c PostgresConfig) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   fmt.Sprintf("%s:%s", c.Host, c.Port),
		Path:   c.DBName,
	}
	return u.String()
}

// PostgresSink executa cargas e upserts idempotentes em raw.contratos via pgx/v5.
type PostgresSink struct {
	conn *pgx.Conn
}

// NewPostgresSink abre uma conexão pgx/v5 com o PostgreSQL configurado.
func NewPostgresSink(ctx context.Context, cfg PostgresConfig) (*PostgresSink, error) {
	conn, err := pgx.Connect(ctx, cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("erro ao conectar ao PostgreSQL (%s:%s/%s): %w", cfg.Host, cfg.Port, cfg.DBName, err)
	}
	return &PostgresSink{conn: conn}, nil
}

// Close encerra a conexão com o banco.
func (s *PostgresSink) Close(ctx context.Context) error {
	if s.conn == nil {
		return nil
	}
	return s.conn.Close(ctx)
}

// Upsert carrega os registros em tabela temporária via protocolo COPY e executa
// INSERT ... ON CONFLICT (cdunidadegestora, nucontrato) DO UPDATE dentro de uma única transação.
func (s *PostgresSink) Upsert(ctx context.Context, rows []normalizer.Row, opts UpsertOptions) (*UpsertResult, error) {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar transação: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// 1. Garante índice único necessário para ON CONFLICT (idempotente).
	if _, err := tx.Exec(ctx,
		`CREATE UNIQUE INDEX IF NOT EXISTS ux_raw_contratos_ug_contrato
		 ON raw.contratos (cdunidadegestora, nucontrato)`,
	); err != nil {
		return nil, fmt.Errorf("erro ao garantir índice único em raw.contratos: %w", err)
	}

	// 2. Cria tabela temporária com o mesmo layout físico de raw.contratos.
	if _, err := tx.Exec(ctx,
		`CREATE TEMP TABLE tmp_contratos_upsert
		 (LIKE raw.contratos INCLUDING DEFAULTS) ON COMMIT DROP`,
	); err != nil {
		return nil, fmt.Errorf("erro ao criar tabela temporária de upsert: %w", err)
	}

	// 3. Carga rápida em lote via protocolo COPY do PostgreSQL.
	copyRows := make([][]any, len(rows))
	for i, r := range rows {
		copyRows[i] = []any(r)
	}
	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"tmp_contratos_upsert"},
		normalizer.ExpectedColumns,
		pgx.CopyFromRows(copyRows),
	); err != nil {
		return nil, fmt.Errorf("erro no COPY para tabela temporária: %w", err)
	}

	// 4. Preview exato de impacto antes de alterar raw.contratos.
	var preview UpsertPreview
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM raw.contratos`).Scan(&preview.TotalAtual); err != nil {
		return nil, fmt.Errorf("erro ao contar raw.contratos: %w", err)
	}
	if err := tx.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE r.nucontrato IS NULL) AS novas,
			count(*) FILTER (WHERE r.nucontrato IS NOT NULL) AS atualizadas
		FROM tmp_contratos_upsert t
		LEFT JOIN raw.contratos r
		  ON r.cdunidadegestora = t.cdunidadegestora
		 AND r.nucontrato = t.nucontrato
	`).Scan(&preview.Novas, &preview.Atualizadas); err != nil {
		return nil, fmt.Errorf("erro ao calcular preview de impacto: %w", err)
	}
	preview.Preservadas = preview.TotalAtual - preview.Atualizadas

	res := &UpsertResult{Preview: preview}

	if opts.DryRun {
		return res, nil
	}
	if opts.Confirm != nil && !opts.Confirm(preview) {
		return res, nil
	}

	// 5. Upsert atômico em raw.contratos.
	colsSQL := strings.Join(normalizer.ExpectedColumns, ", ")
	keySet := make(map[string]bool, len(normalizer.KeyColumns))
	for _, k := range normalizer.KeyColumns {
		keySet[k] = true
	}
	updateParts := make([]string, 0, len(normalizer.ExpectedColumns)-len(normalizer.KeyColumns))
	for _, col := range normalizer.ExpectedColumns {
		if !keySet[col] {
			updateParts = append(updateParts, fmt.Sprintf("%s = EXCLUDED.%s", col, col))
		}
	}
	upsertSQL := fmt.Sprintf(`
		WITH upserted AS (
			INSERT INTO raw.contratos (%s)
			SELECT %s FROM tmp_contratos_upsert
			ON CONFLICT (cdunidadegestora, nucontrato) DO UPDATE
			SET %s
			RETURNING (xmax = 0) AS inserted
		)
		SELECT
			count(*) FILTER (WHERE inserted) AS real_inseridas,
			count(*) FILTER (WHERE NOT inserted) AS real_atualizadas
		FROM upserted
	`, colsSQL, colsSQL, strings.Join(updateParts, ", "))

	if err := tx.QueryRow(ctx, upsertSQL).Scan(&res.Inseridas, &res.Atualizadas); err != nil {
		return nil, fmt.Errorf("erro ao executar upsert em raw.contratos: %w", err)
	}

	// 6. Bootstrap e registro de metadados em control.pipeline_metadata.
	if _, err := tx.Exec(ctx, `
		CREATE SCHEMA IF NOT EXISTS control;
		CREATE TABLE IF NOT EXISTS control.pipeline_metadata (
			chave varchar primary key,
			valor varchar,
			atualizado_em timestamp
		);
	`); err != nil {
		return nil, fmt.Errorf("erro no bootstrap de control.pipeline_metadata: %w", err)
	}

	if res.Inseridas > 0 || res.Atualizadas > 0 {
		val := fmt.Sprintf("inserted=%d,updated=%d", res.Inseridas, res.Atualizadas)
		if _, err := tx.Exec(ctx, `
			INSERT INTO control.pipeline_metadata (chave, valor, atualizado_em)
			VALUES ('contratos_manual_upsert', $1, now())
			ON CONFLICT (chave) DO UPDATE
				SET valor = EXCLUDED.valor,
					atualizado_em = EXCLUDED.atualizado_em
		`, val); err != nil {
			return nil, fmt.Errorf("erro ao atualizar control.pipeline_metadata: %w", err)
		}
	}

	if err := tx.QueryRow(ctx, `SELECT count(*) FROM raw.contratos`).Scan(&res.TotalFinal); err != nil {
		return nil, fmt.Errorf("erro ao contar total final em raw.contratos: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("erro ao efetuar commit da transação: %w", err)
	}
	res.Applied = true
	return res, nil
}
