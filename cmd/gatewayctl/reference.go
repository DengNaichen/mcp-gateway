package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/reference"
)

func runReferenceCommand(args []string, opts gatewayCommandOptions, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: gatewayctl ref list | read [pack] [path] | import <pack_id> <dir> | delete <pack_id>")
	}
	ctx := context.Background()
	var adminToken string
	if args[0] == "import" || args[0] == "delete" {
		adminToken = os.Getenv("GATEWAY_ADMIN_TOKEN")
	}
	client := apiclient.New(opts.Endpoint, apiclient.WithTimeout(190*time.Second),
		apiclient.WithToken(os.Getenv("GATEWAY_TOKEN")), apiclient.WithAdminToken(adminToken))
	switch args[0] {
	case "list", "read":
		return readReference(ctx, client, opts, args, stdout)
	case "import":
		return importReference(ctx, client, args[1:], stdout)
	case "delete":
		if len(args) != 2 {
			return fmt.Errorf("ref delete requires a pack ID")
		}
		if err := client.DeleteReferencePack(ctx, args[1]); err != nil {
			return err
		}
		return writePrettyValueJSON(stdout, apitypes.Deleted{Deleted: true})
	default:
		return fmt.Errorf("unknown ref command %q", args[0])
	}
}

// parseReferenceFlags accepts options before or after the positional paths.
func parseReferenceFlags(flags *flag.FlagSet, args []string) ([]string, error) {
	var options, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}
		options = append(options, arg)
		name, _, inline := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if f := flags.Lookup(name); f != nil && !inline {
			b, ok := f.Value.(interface{ IsBoolFlag() bool })
			if (!ok || !b.IsBoolFlag()) && i+1 < len(args) {
				i++
				options = append(options, args[i])
			}
		}
	}
	return positional, flags.Parse(options)
}

func importReference(ctx context.Context, client *apiclient.Client, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("ref import", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	name := flags.String("name", "", "Pack display name")
	description := flags.String("description", "", "Pack description")
	repos := flags.String("repos", "", "Comma-separated repository IDs or *")
	disabled := flags.Bool("disabled", false, "Disable the pack")
	positional, err := parseReferenceFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) != 2 {
		return fmt.Errorf("ref import requires a pack ID and directory")
	}

	files, err := scanReferenceDirectory(positional[1])
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("reference import directory contains no Markdown files")
	}
	id := positional[0]
	packs, err := client.ReferencePacks(ctx)
	if err != nil {
		return err
	}
	definition := apitypes.SaveReferencePackRequest{ID: id, Name: id, Enabled: true}
	index := slices.IndexFunc(packs, func(pack apitypes.ReferencePack) bool { return pack.ID == id })
	if index >= 0 {
		pack := packs[index]
		definition = apitypes.SaveReferencePackRequest{ID: pack.ID, Name: pack.Name, Description: pack.Description, Enabled: pack.Enabled, Repos: pack.Repos}
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "name":
			definition.Name = *name
		case "description":
			definition.Description = *description
		case "repos":
			definition.Repos = strings.Split(*repos, ",")
			for i := range definition.Repos {
				definition.Repos[i] = strings.TrimSpace(definition.Repos[i])
			}
		case "disabled":
			definition.Enabled = !*disabled
		}
	})
	if len(definition.Repos) == 0 {
		return fmt.Errorf("new reference packs require explicit -repos")
	}
	in := apitypes.ImportReferenceRequest{Files: files}
	if index < 0 || flags.NFlag() > 0 {
		in.Metadata = &definition
	}
	out, err := client.ImportReferencePack(ctx, id, in)
	if err != nil {
		return err
	}
	return writePrettyValueJSON(stdout, out)
}

func scanReferenceDirectory(dir string) ([]apitypes.ReferenceDocInput, error) {
	if dir == "" {
		return nil, fmt.Errorf("reference import requires a directory path")
	}
	dir = filepath.Clean(dir)
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("reference import root must be a directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	rootInfo, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, rootInfo) {
		return nil, fmt.Errorf("reference import root changed during scanning")
	}
	files := []apitypes.ReferenceDocInput{}
	total := 0
	err = fs.WalkDir(root.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || rel == "." {
			return walkErr
		}
		if strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := root.Lstat(rel)
		if err != nil {
			return err
		}
		if entry.IsDir() && !info.IsDir() {
			return fs.SkipDir
		}
		ext := strings.ToLower(path.Ext(rel))
		if !info.Mode().IsRegular() || (ext != ".md" && ext != ".markdown") {
			return nil
		}
		normalized, err := reference.NormalizePath(norm.NFC.String(rel))
		if err != nil {
			return err
		}
		if len(files) == reference.MaxDocs || info.Size() > reference.MaxDocBytes {
			return fmt.Errorf("reference snapshot exceeds a document limit")
		}
		body, err := readReferenceFile(root, rel, info)
		if err != nil {
			return err
		}
		total += len(body)
		if total > reference.MaxSnapshotBytes {
			return fmt.Errorf("reference snapshot exceeds 16 MiB")
		}
		files = append(files, apitypes.ReferenceDocInput{Path: normalized, Content: string(body)})
		return nil
	})
	return files, err
}

func readReferenceFile(root *os.Root, rel string, info fs.FileInfo) ([]byte, error) {
	file, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, opened) {
		return nil, fmt.Errorf("reference file changed during scanning")
	}
	body, err := io.ReadAll(io.LimitReader(file, reference.MaxDocBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > reference.MaxDocBytes || !utf8.Valid(body) {
		return nil, fmt.Errorf("reference file must be valid UTF-8 and at most 1 MiB")
	}
	return body, nil
}

func readReference(ctx context.Context, client *apiclient.Client, opts gatewayCommandOptions, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("ref "+args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	offset := flags.Int("offset", 0, "First line to read (1-based)")
	limit := flags.Int("limit", 0, "Maximum lines per page")
	raw := flags.Bool("raw", false, "Print the Markdown body")
	positional, err := parseReferenceFlags(flags, args[1:])
	if err != nil {
		return err
	}
	if (args[0] == "list" && (len(positional) != 0 || flags.NFlag() != 0)) || len(positional) > 2 {
		return fmt.Errorf("usage: gatewayctl ref list | read [pack] [path] [-offset N] [-limit N] [-raw]")
	}
	req := apitypes.ReadReferenceRequest{Offset: *offset, Limit: *limit}
	if len(positional) > 0 {
		req.Pack = positional[0]
	}
	if len(positional) == 2 {
		req.Path = positional[1]
	}
	result, err := client.ReadReference(ctx, req, func(body []byte) (string, error) {
		return signGatewayScope(opts.ScopeMode, opts.Agent, "read_reference", body, "")
	})
	if err != nil {
		return err
	}
	if *raw {
		_, err := io.WriteString(stdout, result.Markdown)
		return err
	}
	return writePrettyValueJSON(stdout, result)
}
