package regex

import (
	"strings"
	"testing"
)

func BenchmarkD457ABStar255(b *testing.B) {
	re, err := Compile(`\(a*b*\)\{0,255\}`, Options{Magic: true})
	if err != nil {
		b.Fatal(err)
	}
	in := []rune(strings.Repeat("ab", 40) + "z")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, ok := re.MatchAt(in, 0)
		if !ok || m.End != 80 {
			b.Fatalf("unexpected %+v %v", m, ok)
		}
	}
}

func BenchmarkD457XY200_20(b *testing.B) {
	re, err := Compile(`\(x\{0,3\}y\{0,3\}\)\{1,200\}`, Options{Magic: true})
	if err != nil {
		b.Fatal(err)
	}
	in := []rune(strings.Repeat("xy", 20) + "z")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, ok := re.MatchAt(in, 0)
		if !ok || m.End != 40 {
			b.Fatalf("unexpected %+v %v", m, ok)
		}
	}
}

func BenchmarkD457XY200_40(b *testing.B) {
	re, err := Compile(`\(x\{0,3\}y\{0,3\}\)\{1,200\}`, Options{Magic: true})
	if err != nil {
		b.Fatal(err)
	}
	in := []rune(strings.Repeat("xy", 40) + "z")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, ok := re.MatchAt(in, 0)
		if !ok || m.End != 80 {
			b.Fatalf("unexpected %+v %v", m, ok)
		}
	}
}

func BenchmarkD457NestedXY200(b *testing.B) {
	re, err := Compile(`((x{0,3}y{0,3}){1,200}){1,200}`, Options{Magic: true, Extended: true})
	if err != nil {
		b.Fatal(err)
	}
	in := []rune(strings.Repeat("xy", 40) + "z")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, ok := re.MatchAt(in, 0)
		if !ok || m.End != 80 {
			b.Fatalf("unexpected %+v %v", m, ok)
		}
	}
}

func BenchmarkD457NestedA255(b *testing.B) {
	re, err := Compile(`(a{0,255}){0,255}`, Options{Magic: true, Extended: true})
	if err != nil {
		b.Fatal(err)
	}
	in := []rune(strings.Repeat("a", 100))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m, ok := re.MatchAt(in, 0)
		if !ok || m.End != 100 {
			b.Fatalf("unexpected %+v %v", m, ok)
		}
	}
}

func BenchmarkOrdinaryWorkload(b *testing.B) {
	lines := [][]rune{
		[]rune("	if err := re.MatchAt(in, pos); err != nil {"),
		[]rune("static void repeat(struct parse *p, sopno start, int from, int to)"),
		[]rune("The quick brown fox jumps over the lazy dog near the river bank."),
		[]rune(strings.Repeat("alpha,beta,gamma,delta,", 20)),
	}
	cases := []struct {
		name string
		pat  string
		opts Options
	}{
		{"Literal", "MatchAt", Options{Magic: true}},
		{"WordBoundary", `\<repeat\>`, Options{Magic: true}},
		{"DotStarMiss", `.*foobar`, Options{Magic: true}},
		{"ClassStar", `[^,]*,`, Options{Magic: true}},
		{"Groups", `\(quick\).*\(dog\)`, Options{Magic: true}},
		{"EREAlt", `(alpha|delta),`, Options{Magic: true, Extended: true}},
	}
	for _, tc := range cases {
		re, err := Compile(tc.pat, tc.opts)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				for _, line := range lines {
					re.MatchAt(line, 0)
				}
			}
		})
	}
}

func BenchmarkCompileLargePatterns(b *testing.B) {
	cases := []struct {
		name string
		pat  string
		opts Options
	}{
		{"ABStar255", `\(a*b*\)\{0,255\}`, Options{Magic: true}},
		{"XY200", `\(x\{0,3\}y\{0,3\}\)\{1,200\}`, Options{Magic: true}},
		{"A255Nested2", `(a{0,255}){0,255}`, Options{Magic: true, Extended: true}},
		{"A255Nested3", `((a{255}){255}){255}`, Options{Magic: true, Extended: true}},
		{"A0_255Nested4", `((((a{0,255}){0,255}){0,255}){0,255})`, Options{Magic: true, Extended: true}},
		{"XY200Nested2", `((x{0,3}y{0,3}){1,200}){1,200}`, Options{Magic: true, Extended: true}},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, err := Compile(tc.pat, tc.opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
