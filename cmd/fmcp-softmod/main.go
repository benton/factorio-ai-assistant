// Command fmcp-softmod injects the factorio_mcp library into a save (or
// removes it), so vanilla clients receive it with the map.
//
//	fmcp-softmod inject <save.zip> [-o out.zip]
//	fmcp-softmod remove <save.zip> [-o out.zip]
//	fmcp-softmod check  <save.zip>   prints absent|current|outdated; exit 0 only if current
//
// Without -o the save is replaced in place and the original kept as <save.zip>.bak.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"bentonroberts.com/factorio/mcp/internal/softmod"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "fmcp-softmod:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 2 && args[0] == "check" {
		in, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		st, err := softmod.Check(in)
		if err != nil {
			return err
		}
		fmt.Println(st)
		if st != softmod.Current {
			os.Exit(3)
		}
		return nil
	}
	if len(args) < 2 || (args[0] != "inject" && args[0] != "remove") {
		return fmt.Errorf("usage: fmcp-softmod inject|remove <save.zip> [-o out.zip] | check <save.zip>")
	}
	op, save := args[0], args[1]
	fl := flag.NewFlagSet(op, flag.ContinueOnError)
	out := fl.String("o", "", "write here instead of replacing the save")
	if err := fl.Parse(args[2:]); err != nil {
		return err
	}
	in, err := os.ReadFile(save)
	if err != nil {
		return err
	}
	fn := softmod.Inject
	if op == "remove" {
		fn = softmod.Remove
	}
	res, err := fn(in)
	if err != nil {
		return err
	}
	dst := *out
	if dst == "" {
		dst = save
		if err := os.WriteFile(save+".bak", in, 0o644); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".fmcp-softmod-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(res); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return err
	}
	fmt.Printf("%s: %s -> %s\n", op, save, dst)
	return nil
}
