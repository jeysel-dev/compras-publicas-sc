package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/csvproc"
	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/normalizer"
	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/seedgen"
	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/sink"
)

const defaultQuarantineFile = "/var/log/compras-publicas/contratos_quarentena.csv"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printUsage(stdout)
		return 0
	}

	switch args[0] {
	case "process":
		return runProcess(args[1:], stdout, stderr, logger)
	case "upsert":
		return runUpsert(args[1:], stdin, stdout, stderr, logger)
	case "gen-seed":
		return runGenSeed(args[1:], stdout, stderr, logger)
	default:
		fmt.Fprintf(stderr, "subcomando desconhecido: %q\n\n", args[0])
		printUsage(stderr)
		return 1
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Uso: ingest <subcomando> [opções]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcomandos:")
	fmt.Fprintln(w, "  process <seed_file> <downloaded_file> <output_file> [--encoding utf-8]")
	fmt.Fprintln(w, "      Filtra colunas conhecidas, repara aspas fora de RFC 4180 e isola inválidas em quarentena.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  upsert <caminho_csv> [--dry-run] [--yes] [--encoding iso-8859-1]")
	fmt.Fprintln(w, "      Valida CSV, carrega via COPY e aplica upsert idempotente em raw.contratos.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  gen-seed <destino_csv>")
	fmt.Fprintln(w, "      Gera o CSV determinístico de seed para testes/CI (spec 033/034).")
}

func runGenSeed(args []string, stdout, stderr io.Writer, logger *slog.Logger) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "uso: ingest gen-seed <destino_csv>")
		return 1
	}
	if err := seedgen.WriteSeedCSV(args[0]); err != nil {
		logger.Error("gen-seed falhou", "erro", err)
		fmt.Fprintf(stderr, "ERRO: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Seed determinístico gerado em %s\n", args[0])
	return 0
}

func runProcess(args []string, stdout, stderr io.Writer, logger *slog.Logger) int {
	fs := flag.NewFlagSet("process", flag.ContinueOnError)
	fs.SetOutput(stderr)
	encoding := fs.String("encoding", "utf-8", "Encoding do CSV baixado (utf-8 ou iso-8859-1)")

	reordered := reorderFlagsFirst(args, map[string]bool{"encoding": true})
	if err := fs.Parse(reordered); err != nil {
		return 1
	}
	pos := fs.Args()
	if len(pos) != 3 {
		fmt.Fprintln(stderr, "uso: ingest process <seed_file> <downloaded_file> <output_file> [--encoding utf-8]")
		return 1
	}

	seedFile, downloadedFile, outputFile := pos[0], pos[1], pos[2]
	quarantineFile := strings.TrimSpace(os.Getenv("QUARANTINE_FILE"))
	if quarantineFile == "" {
		quarantineFile = defaultQuarantineFile
	}

	res, err := csvproc.Process(seedFile, downloadedFile, *encoding)
	if err != nil {
		logger.Error("process_csv falhou", "erro", err)
		fmt.Fprintf(stderr, "ERRO: %v\n", err)
		return 1
	}

	if err := csvproc.WriteOutput(outputFile, res.Header, res.Rows); err != nil {
		logger.Error("falha ao escrever saída", "erro", err)
		fmt.Fprintf(stderr, "ERRO: %v\n", err)
		return 1
	}
	if err := csvproc.AppendQuarantine(quarantineFile, res.Quarantine); err != nil {
		logger.Error("falha ao escrever quarentena", "erro", err)
		fmt.Fprintf(stderr, "ERRO: %v\n", err)
		return 1
	}

	logger.Info("process concluído",
		"total", res.Stats.Total,
		"ok", res.Stats.OK,
		"reparadas", res.Stats.Reparadas,
		"quarentena", res.Stats.Quarentena,
		"quarantine_file", quarantineFile,
	)
	fmt.Fprintf(
		stdout,
		"process_csv: %d linhas lidas | %d ok | %d reparadas | %d em quarentena (%s)\n",
		res.Stats.Total, res.Stats.OK, res.Stats.Reparadas, res.Stats.Quarentena, quarantineFile,
	)
	return 0
}

func runUpsert(args []string, stdin io.Reader, stdout, stderr io.Writer, logger *slog.Logger) int {
	fs := flag.NewFlagSet("upsert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	encoding := fs.String("encoding", "iso-8859-1", "Encoding do CSV (padrão: iso-8859-1)")
	dryRun := fs.Bool("dry-run", false, "Valida e mostra preview de impacto sem gravar no banco")
	yes := fs.Bool("yes", false, "Aplica o upsert sem prompt interativo de confirmação")

	reordered := reorderFlagsFirst(args, map[string]bool{"encoding": true})
	if err := fs.Parse(reordered); err != nil {
		return 1
	}
	pos := fs.Args()
	if len(pos) != 1 {
		fmt.Fprintln(stderr, "uso: ingest upsert <caminho_csv> [--dry-run] [--yes] [--encoding iso-8859-1]")
		return 1
	}
	csvPath := pos[0]

	rows, stats, err := normalizer.LoadAndPrepareCSV(csvPath, *encoding)
	if err != nil {
		logger.Error("validação do CSV falhou", "erro", err)
		fmt.Fprintf(stderr, "ERRO DE VALIDAÇÃO: %v\n", err)
		return 1
	}

	logger.Info("CSV validado",
		"total_lidas", stats.TotalLidas,
		"reparadas", stats.Reparadas,
		"duplicadas_descartadas", stats.DuplicadasDescartadas,
		"prontas", stats.Prontas,
	)
	fmt.Fprintf(
		stdout,
		"CSV validado: %d linhas lidas | %d reparadas | %d duplicadas descartadas | %d prontas para upsert\n",
		stats.TotalLidas, stats.Reparadas, stats.DuplicadasDescartadas, stats.Prontas,
	)

	ctx := context.Background()
	pgSink, err := sink.NewPostgresSink(ctx, sink.PostgresConfigFromEnv())
	if err != nil {
		logger.Error("falha de conexão PostgreSQL", "erro", err)
		fmt.Fprintf(stderr, "ERRO: %v\n", err)
		return 1
	}
	defer pgSink.Close(ctx)

	var confirmFn func(sink.UpsertPreview) bool
	if !*yes && !*dryRun {
		confirmFn = func(p sink.UpsertPreview) bool {
			printPreview(stdout, p)
			fmt.Fprint(stdout, "Confirmar upsert em raw.contratos? [s/N] ")
			sc := bufio.NewScanner(stdin)
			if !sc.Scan() {
				return false
			}
			resp := strings.ToLower(strings.TrimSpace(sc.Text()))
			return resp == "s" || resp == "sim" || resp == "y" || resp == "yes"
		}
	}

	res, err := pgSink.Upsert(ctx, rows, sink.UpsertOptions{
		DryRun:  *dryRun,
		Confirm: confirmFn,
	})
	if err != nil {
		logger.Error("upsert falhou", "erro", err)
		fmt.Fprintf(stderr, "ERRO: %v\n", err)
		return 1
	}

	if confirmFn == nil {
		printPreview(stdout, res.Preview)
	}

	if *dryRun {
		fmt.Fprintln(stdout, "Dry-run concluído: nenhuma alteração aplicada.")
		return 0
	}
	if !res.Applied {
		fmt.Fprintln(stdout, "Operação cancelada pelo usuário.")
		return 0
	}

	logger.Info("upsert concluído",
		"inseridas", res.Inseridas,
		"atualizadas", res.Atualizadas,
		"total_final", res.TotalFinal,
	)
	fmt.Fprintf(
		stdout,
		"Upsert concluído com sucesso: +%d inseridas | ~%d atualizadas | total em raw.contratos=%d\n",
		res.Inseridas, res.Atualizadas, res.TotalFinal,
	)
	return 0
}

func printPreview(w io.Writer, p sink.UpsertPreview) {
	fmt.Fprintf(
		w,
		"Impacto estimado em raw.contratos (atual=%d): +%d novas | ~%d atualizadas | %d preservadas fora do CSV\n",
		p.TotalAtual, p.Novas, p.Atualizadas, p.Preservadas,
	)
}

// reorderFlagsFirst permite passar flags depois dos argumentos posicionais
// (ex.: `ingest upsert arquivo.csv --dry-run`), imitando argparse do Python.
func reorderFlagsFirst(args []string, takesValue map[string]bool) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			flags = append(flags, arg)
			name := strings.TrimLeft(arg, "-")
			if !strings.Contains(name, "=") && takesValue[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			positional = append(positional, arg)
		}
	}
	return append(flags, positional...)
}
