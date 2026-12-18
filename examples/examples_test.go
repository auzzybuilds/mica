package examples_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/auzzybuilds/mica/internal/engine"
	"github.com/auzzybuilds/mica/internal/vm"
)

func TestExamples(t *testing.T) {
	cases := []struct {
		file string
		want string
	}{
		{
			file: "fib.mica",
			want: "fib(0) = 0\nfib(1) = 1\nfib(2) = 1\nfib(3) = 2\nfib(4) = 3\nfib(5) = 5\nfib(6) = 8\nfib(7) = 13\nfib(8) = 21\nfib(9) = 34\nfib(10) = 55\n",
		},
		{
			file: "fizzbuzz.mica",
			want: "1 2 Fizz 4 Buzz Fizz 7 8 Fizz Buzz 11 Fizz 13 14 FizzBuzz\n",
		},
		{
			file: "closures.mica",
			want: "11 12 13\n15 21\n16\n",
		},
		{
			file: "quicksort.mica",
			want: "[1, 2, 3, 3, 4, 5, 6, 7, 8, 9, 10]\n[]\n[42]\n[\"apple\", \"orange\", \"pear\"]\n",
		},
		{
			file: "wordcount.mica",
			want: "brown: 1\ndog: 1\nfox: 2\njumps: 1\nlazy: 1\nover: 1\nquick: 1\nthe: 3\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(".", tc.file))
			if err != nil {
				t.Fatalf("read example: %v", err)
			}
			out, _, err := engine.Execute(string(data), vm.Options{})
			if err != nil {
				t.Fatalf("run example: %v", err)
			}
			if out != tc.want {
				t.Errorf("output mismatch\ngot:\n%s\nwant:\n%s", out, tc.want)
			}
		})
	}
}
