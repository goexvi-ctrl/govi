package shell

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func init() {
	reg("grep", "search input for a pattern", biGrep)
	reg("head", "output the first lines of input", biHead)
	reg("tail", "output the last lines of input", biTail)
	reg("wc", "count lines, words, and bytes", biWc)
	reg("sort", "sort lines", biSort)
	reg("uniq", "filter adjacent duplicate lines", biUniq)
	reg("tr", "translate or delete characters", biTr)
	reg("cut", "select fields or characters from lines", biCut)
	reg("tee", "copy input to files and standard output", biTee)
	reg("basename", "strip directory (and suffix) from a path", biBasename)
	reg("dirname", "strip the last path component", biDirname)
}

// readLines reads all lines from r (final line without newline included).
func readLines(r io.Reader) []string {
	var lines []string
	for {
		line, err := readLine(r)
		if err != nil {
			if line != "" {
				lines = append(lines, line)
			}
			return lines
		}
		lines = append(lines, line)
	}
}

// forEachInput runs fn over each named file, or stdin if no names.
func forEachInput(sio *IO, cmd string, names []string, fn func(name string, r io.Reader)) int {
	if len(names) == 0 {
		fn("", sio.in)
		return 0
	}
	status := 0
	for _, p := range names {
		if p == "-" {
			fn("-", sio.in)
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			status = errf(sio, cmd, "%s: %v", p, pathErr(err))
			continue
		}
		fn(p, f)
		f.Close()
	}
	return status
}

func biGrep(s *Shell, sio *IO, args []string) int {
	type grepOpts struct {
		IgnoreCase bool `getopt:"-i ignore case"`
		Invert     bool `getopt:"-v select non-matching lines"`
		LineNum    bool `getopt:"-n prefix output with line numbers"`
		Count      bool `getopt:"-c print only a count of matching lines"`
		Quiet      bool `getopt:"-q suppress output; exit status only"`
		Fixed      bool `getopt:"-F match a fixed string, not a pattern"`
		Extended   bool `getopt:"-E extended regular expression (default)"`
		FilesWith  bool `getopt:"-l print only names of files with matches"`
	}
	opts := &grepOpts{}
	rest, ok := parseFlags("grep", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		return errf(sio, "grep", "usage: grep [-ivncqFEl] pattern [file...]")
	}
	pat := rest[0]
	if opts.Fixed {
		pat = regexp.QuoteMeta(pat)
	}
	if opts.IgnoreCase {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		errf(sio, "grep", "bad pattern: %v", err)
		return 2
	}
	files := rest[1:]
	multi := len(files) > 1
	matched := false
	st := forEachInput(sio, "grep", files, func(name string, r io.Reader) {
		count := 0
		lineNo := 0
		for {
			line, rerr := readLine(r)
			if rerr != nil && line == "" {
				break
			}
			lineNo++
			m := re.MatchString(line)
			if m != opts.Invert {
				matched = true
				count++
				if opts.Quiet {
					return
				}
				if opts.FilesWith {
					fmt.Fprintln(sio.out, name)
					return
				}
				if !opts.Count {
					prefix := ""
					if multi {
						prefix = name + ":"
					}
					if opts.LineNum {
						prefix += strconv.Itoa(lineNo) + ":"
					}
					if _, werr := fmt.Fprintln(sio.out, prefix+line); werr != nil {
						return
					}
				}
			}
			if rerr != nil {
				break
			}
		}
		if opts.Count && !opts.Quiet {
			prefix := ""
			if multi {
				prefix = name + ":"
			}
			fmt.Fprintln(sio.out, prefix+strconv.Itoa(count))
		}
	})
	if st != 0 {
		return 2
	}
	if matched {
		return 0
	}
	return 1
}

func biHead(s *Shell, sio *IO, args []string) int {
	type headOpts struct {
		Lines int `getopt:"-n=NUM number of lines to print"`
	}
	opts := &headOpts{Lines: 10}
	rest, ok := parseFlags("head", opts, args, sio)
	if !ok {
		return 2
	}
	multi := len(rest) > 1
	return forEachInput(sio, "head", rest, func(name string, r io.Reader) {
		if multi {
			fmt.Fprintf(sio.out, "==> %s <==\n", name)
		}
		for i := 0; i < opts.Lines; i++ {
			line, err := readLine(r)
			if err != nil && line == "" {
				break
			}
			fmt.Fprintln(sio.out, line)
			if err != nil {
				break
			}
		}
	})
}

func biTail(s *Shell, sio *IO, args []string) int {
	type tailOpts struct {
		Lines int `getopt:"-n=NUM number of lines to print"`
	}
	opts := &tailOpts{Lines: 10}
	rest, ok := parseFlags("tail", opts, args, sio)
	if !ok {
		return 2
	}
	multi := len(rest) > 1
	return forEachInput(sio, "tail", rest, func(name string, r io.Reader) {
		if multi {
			fmt.Fprintf(sio.out, "==> %s <==\n", name)
		}
		lines := readLines(r)
		start := len(lines) - opts.Lines
		if start < 0 {
			start = 0
		}
		for _, l := range lines[start:] {
			fmt.Fprintln(sio.out, l)
		}
	})
}

func biWc(s *Shell, sio *IO, args []string) int {
	type wcOpts struct {
		Lines bool `getopt:"-l count lines"`
		Words bool `getopt:"-w count words"`
		Bytes bool `getopt:"-c count bytes"`
	}
	opts := &wcOpts{}
	rest, ok := parseFlags("wc", opts, args, sio)
	if !ok {
		return 2
	}
	all := !opts.Lines && !opts.Words && !opts.Bytes
	var tl, tw, tc int64
	count := func(r io.Reader) (l, w, c int64) {
		buf := make([]byte, 32*1024)
		inWord := false
		for {
			n, err := r.Read(buf)
			for _, b := range buf[:n] {
				c++
				if b == '\n' {
					l++
				}
				space := b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\v' || b == '\f'
				if space {
					inWord = false
				} else if !inWord {
					inWord = true
					w++
				}
			}
			if err != nil {
				return
			}
		}
	}
	show := func(l, w, c int64, name string) {
		var parts []string
		if all || opts.Lines {
			parts = append(parts, fmt.Sprintf("%8d", l))
		}
		if all || opts.Words {
			parts = append(parts, fmt.Sprintf("%8d", w))
		}
		if all || opts.Bytes {
			parts = append(parts, fmt.Sprintf("%8d", c))
		}
		if name != "" {
			parts = append(parts, " "+name)
		}
		fmt.Fprintln(sio.out, strings.Join(parts, ""))
	}
	st := forEachInput(sio, "wc", rest, func(name string, r io.Reader) {
		l, w, c := count(r)
		tl, tw, tc = tl+l, tw+w, tc+c
		show(l, w, c, name)
	})
	if len(rest) > 1 {
		show(tl, tw, tc, "total")
	}
	return st
}

func biSort(s *Shell, sio *IO, args []string) int {
	type sortOpts struct {
		Reverse bool `getopt:"-r reverse the result"`
		Numeric bool `getopt:"-n compare numerically"`
		Unique  bool `getopt:"-u output only unique lines"`
	}
	opts := &sortOpts{}
	rest, ok := parseFlags("sort", opts, args, sio)
	if !ok {
		return 2
	}
	var lines []string
	st := forEachInput(sio, "sort", rest, func(name string, r io.Reader) {
		lines = append(lines, readLines(r)...)
	})
	numPrefix := func(l string) float64 {
		l = strings.TrimLeft(l, " \t")
		end := 0
		for end < len(l) && (l[end] >= '0' && l[end] <= '9' || l[end] == '-' || l[end] == '+' || l[end] == '.') {
			end++
		}
		f, _ := strconv.ParseFloat(l[:end], 64)
		return f
	}
	sort.SliceStable(lines, func(i, j int) bool {
		var less bool
		if opts.Numeric {
			a, b := numPrefix(lines[i]), numPrefix(lines[j])
			if a != b {
				less = a < b
			} else {
				less = lines[i] < lines[j]
			}
		} else {
			less = lines[i] < lines[j]
		}
		if opts.Reverse {
			return !less
		}
		return less
	})
	var prev string
	first := true
	for _, l := range lines {
		if opts.Unique && !first && l == prev {
			continue
		}
		fmt.Fprintln(sio.out, l)
		prev = l
		first = false
	}
	return st
}

func biUniq(s *Shell, sio *IO, args []string) int {
	type uniqOpts struct {
		Count bool `getopt:"-c prefix lines with occurrence counts"`
		Dups  bool `getopt:"-d only print duplicated lines"`
		Uniq  bool `getopt:"-u only print non-repeated lines"`
	}
	opts := &uniqOpts{}
	rest, ok := parseFlags("uniq", opts, args, sio)
	if !ok {
		return 2
	}
	var lines []string
	st := forEachInput(sio, "uniq", rest, func(name string, r io.Reader) {
		lines = append(lines, readLines(r)...)
	})
	emit := func(line string, count int) {
		if opts.Dups && count < 2 {
			return
		}
		if opts.Uniq && count > 1 {
			return
		}
		if opts.Count {
			fmt.Fprintf(sio.out, "%7d %s\n", count, line)
		} else {
			fmt.Fprintln(sio.out, line)
		}
	}
	for i := 0; i < len(lines); {
		j := i
		for j < len(lines) && lines[j] == lines[i] {
			j++
		}
		emit(lines[i], j-i)
		i = j
	}
	return st
}

// expandTrSet expands ranges like a-z in a tr set.
func expandTrSet(set string) []byte {
	var out []byte
	for i := 0; i < len(set); i++ {
		c := set[i]
		if c == '\\' && i+1 < len(set) {
			s, _ := expandEscapes(set[i : i+2])
			out = append(out, s...)
			i++
			continue
		}
		if i+2 < len(set) && set[i+1] == '-' && set[i+2] >= c {
			for r := c; r <= set[i+2]; r++ {
				out = append(out, r)
			}
			i += 2
			continue
		}
		out = append(out, c)
	}
	return out
}

func biTr(s *Shell, sio *IO, args []string) int {
	type trOpts struct {
		Delete  bool `getopt:"-d delete characters in set1"`
		Squeeze bool `getopt:"-s squeeze repeated output characters"`
	}
	opts := &trOpts{}
	rest, ok := parseFlags("tr", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) < 1 || (!opts.Delete && len(rest) < 2) {
		return errf(sio, "tr", "usage: tr [-ds] set1 [set2]")
	}
	set1 := expandTrSet(rest[0])
	var set2 []byte
	if len(rest) > 1 {
		set2 = expandTrSet(rest[1])
	}
	tbl := map[byte]int{} // -1 = delete
	for i, c := range set1 {
		if opts.Delete {
			tbl[c] = -1
		} else if len(set2) > 0 {
			j := i
			if j >= len(set2) {
				j = len(set2) - 1
			}
			tbl[c] = int(set2[j])
		}
	}
	buf := make([]byte, 32*1024)
	var lastOut int = -1
	for {
		n, err := sio.in.Read(buf)
		var out []byte
		for _, b := range buf[:n] {
			v, hit := tbl[b]
			if hit && v == -1 {
				continue
			}
			ob := b
			if hit {
				ob = byte(v)
			}
			if opts.Squeeze && int(ob) == lastOut {
				continue
			}
			out = append(out, ob)
			lastOut = int(ob)
		}
		if len(out) > 0 {
			if _, werr := sio.out.Write(out); werr != nil {
				return 0
			}
		}
		if err != nil {
			return 0
		}
	}
}

// parseRanges parses a cut -f/-c list like "1,3-5,7-".
type cutRange struct{ lo, hi int } // 1-based, hi = -1 means open

func parseRanges(spec string) ([]cutRange, error) {
	var out []cutRange
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi := 1, -1
		if idx := strings.IndexByte(part, '-'); idx >= 0 {
			if idx > 0 {
				n, err := strconv.Atoi(part[:idx])
				if err != nil {
					return nil, fmt.Errorf("bad range %q", part)
				}
				lo = n
			}
			if idx+1 < len(part) {
				n, err := strconv.Atoi(part[idx+1:])
				if err != nil {
					return nil, fmt.Errorf("bad range %q", part)
				}
				hi = n
			}
		} else {
			n, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("bad range %q", part)
			}
			lo, hi = n, n
		}
		out = append(out, cutRange{lo, hi})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty list")
	}
	return out, nil
}

func inRanges(rs []cutRange, i int) bool {
	for _, r := range rs {
		if i >= r.lo && (r.hi == -1 || i <= r.hi) {
			return true
		}
	}
	return false
}

func biCut(s *Shell, sio *IO, args []string) int {
	type cutOpts struct {
		Fields string `getopt:"-f=LIST select fields"`
		Chars  string `getopt:"-c=LIST select characters"`
		Delim  string `getopt:"-d=CHAR field delimiter (default TAB)"`
	}
	opts := &cutOpts{}
	rest, ok := parseFlags("cut", opts, args, sio)
	if !ok {
		return 2
	}
	if (opts.Fields == "") == (opts.Chars == "") {
		return errf(sio, "cut", "specify exactly one of -f or -c")
	}
	spec := opts.Fields
	if spec == "" {
		spec = opts.Chars
	}
	ranges, err := parseRanges(spec)
	if err != nil {
		return errf(sio, "cut", "%v", err)
	}
	delim := "\t"
	if opts.Delim != "" {
		delim = opts.Delim[:1]
	}
	return forEachInput(sio, "cut", rest, func(name string, r io.Reader) {
		for {
			line, rerr := readLine(r)
			if rerr != nil && line == "" {
				break
			}
			if opts.Chars != "" {
				var b strings.Builder
				for i, ch := range []rune(line) {
					if inRanges(ranges, i+1) {
						b.WriteRune(ch)
					}
				}
				fmt.Fprintln(sio.out, b.String())
			} else {
				if !strings.Contains(line, delim) {
					fmt.Fprintln(sio.out, line)
				} else {
					fields := strings.Split(line, delim)
					var keep []string
					for i, f := range fields {
						if inRanges(ranges, i+1) {
							keep = append(keep, f)
						}
					}
					fmt.Fprintln(sio.out, strings.Join(keep, delim))
				}
			}
			if rerr != nil {
				break
			}
		}
	})
}

func biTee(s *Shell, sio *IO, args []string) int {
	type teeOpts struct {
		Append bool `getopt:"-a append to files instead of overwriting"`
	}
	opts := &teeOpts{}
	rest, ok := parseFlags("tee", opts, args, sio)
	if !ok {
		return 2
	}
	writers := []io.Writer{sio.out}
	status := 0
	for _, p := range rest {
		flags := os.O_WRONLY | os.O_CREATE
		if opts.Append {
			flags |= os.O_APPEND
		} else {
			flags |= os.O_TRUNC
		}
		f, err := os.OpenFile(p, flags, 0666)
		if err != nil {
			status = errf(sio, "tee", "%s: %v", p, pathErr(err))
			continue
		}
		defer f.Close()
		writers = append(writers, f)
	}
	io.Copy(io.MultiWriter(writers...), sio.in)
	return status
}

func biBasename(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, "basename", "missing operand")
	}
	p := strings.TrimRight(args[0], "/")
	if p == "" {
		p = "/"
	}
	if i := strings.LastIndexByte(p, '/'); i >= 0 && p != "/" {
		p = p[i+1:]
	}
	if len(args) > 1 && args[1] != p {
		p = strings.TrimSuffix(p, args[1])
	}
	fmt.Fprintln(sio.out, p)
	return 0
}

func biDirname(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, "dirname", "missing operand")
	}
	p := strings.TrimRight(args[0], "/")
	i := strings.LastIndexByte(p, '/')
	switch {
	case p == "":
		p = "/"
	case i < 0:
		p = "."
	case i == 0:
		p = "/"
	default:
		p = p[:i]
	}
	fmt.Fprintln(sio.out, p)
	return 0
}
