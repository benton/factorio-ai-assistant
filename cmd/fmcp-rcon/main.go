// Command fmcp-rcon sends one RCON command and prints the reply. A dev tool.
// The command comes from the arguments, or from stdin when the only argument is "-".
//
//	FACTORIO_RCON_ADDR=127.0.0.1:27115 FACTORIO_RCON_PASSWORD=dev fmcp-rcon '/sc rcon.print(game.tick)'
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"bentonroberts.com/factorio/mcp/internal/adapter/rcon"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: fmcp-rcon <command> | fmcp-rcon - < file")
		os.Exit(2)
	}
	cmd := strings.Join(os.Args[1:], " ")
	if cmd == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		cmd = string(b)
	}
	c := rcon.Dial(os.Getenv("FACTORIO_RCON_ADDR"), os.Getenv("FACTORIO_RCON_PASSWORD"))
	defer c.Close()
	out, err := c.Execute(context.Background(), cmd)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(out)
}
