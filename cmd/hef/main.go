package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/youngwoocho02/human-eye-filter/internal/humaneye"
)

var Version = "dev"

func main() {
	code, err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if code == 0 && (len(os.Args) == 1 || os.Args[1] != "update") {
		printUpdateNotice()
	}
	os.Exit(code)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if len(args) > 0 && args[0] == "update" {
		return runUpdate(args[1:], stdout, stderr)
	}

	flags := flag.NewFlagSet("hef", flag.ContinueOnError)
	flags.SetOutput(stderr)

	options := humaneye.DefaultOptions()
	var showVersion bool
	flags.BoolVar(&showVersion, "version", false, "print version and exit")
	flags.IntVar(&options.MaxLines, "max-lines", options.MaxLines, "maximum output lines")
	flags.IntVar(&options.MaxChars, "max-chars", options.MaxChars, "maximum output characters")
	flags.Int64Var(&options.MaxInputBytes, "max-input-bytes", options.MaxInputBytes, "maximum raw bytes retained from the beginning and end")
	flags.StringVar(&options.Focus, "focus", options.Focus, "comma-separated keywords to keep before generic samples")
	flags.BoolVar(&options.RawOnFail, "raw-on-fail", options.RawOnFail, "print raw input if reduction fails")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		return 2, err
	}

	if showVersion {
		_, _ = fmt.Fprintln(stdout, Version)
		return 0, nil
	}

	rest := flags.Args()
	if len(rest) > 0 && rest[0] == "version" {
		_, _ = fmt.Fprintln(stdout, Version)
		return 0, nil
	}

	input, err := readBounded(stdin, options.MaxInputBytes)
	if err != nil {
		return 1, err
	}

	output, err := humaneye.Reduce(string(input), options)
	if err != nil {
		if options.RawOnFail {
			_, _ = stdout.Write(input)
			return 0, nil
		}

		return 1, err
	}

	_, err = io.WriteString(stdout, output)
	if err != nil {
		return 1, err
	}

	return 0, nil
}

func readBounded(reader io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = humaneye.DefaultOptions().MaxInputBytes
	}

	input, err := io.ReadAll(io.LimitReader(reader, maxBytes))
	if err != nil || int64(len(input)) < maxBytes {
		return input, err
	}
	split := len(input) / 2
	for split < len(input)-1 && !utf8.RuneStart(input[split]) {
		split++
	}
	for split > 0 && !utf8.RuneStart(input[split]) {
		split--
	}
	head, tail := input[:split], input[split:]
	var omitted int64
	var offset int
	for {
		n, err := io.ReadFull(reader, tail)
		omitted += int64(n)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			offset = n
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if omitted == 0 {
		return input, nil
	}
	end := append(tail[offset:len(tail):len(tail)], tail[:offset]...)
	for len(end) > 0 && !utf8.RuneStart(end[0]) {
		end = end[1:]
	}
	omitted += maxBytes - int64(len(head)+len(end))
	marker := fmt.Sprintf("\n... <hef input limit reached: omitted %d more raw bytes. Narrow the command or increase -max-input-bytes.>\n", omitted)
	input = append(head[:len(head):len(head)], marker...)
	input = append(input, end...)
	return input, nil
}
