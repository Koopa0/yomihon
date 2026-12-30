package vault

import (
	"slices"
	"strings"
	"testing"
)

// Each list is in the order a reader expects of a folder: by the numbers in the
// names, whether they are written 2, 10 or 十二, then by letters whatever their
// case. A Chinese numeral is a number only where it is used as one.
func TestPathsSortTheWayTheirNumbersRead(t *testing.T) {
	t.Parallel()
	for _, list := range []string{
		"第一課 物質.md|第二課 空氣.md|第三課 水.md",
		"第二課.md|第九課.md|第十課.md|第十二課.md|第二十課.md",
		"第九十九課.md|第一百課.md|第一百零五課.md",
		"第1課.md|第2課.md|第三課.md|第10課.md",
		"2026-07-28.md|2026-07-29.md|2026-07-30.md|Notes.md",
		"01-intro.md|02-setup.md|10-appendix.md|Notes.md|README.md",
		"Chapter 2.md|Chapter 10.md|Chapter Intro.md",
		"2 Areas/b.md|10 Archive/z.md|notes/a.md",
		"一．a.md|二. b.md|三、c.md|四-d.md|五_e.md|六 f.md|Zed.md",
		"一單元.md|二課.md|三節.md|四回.md|五篇.md|六期.md|七話.md|八卷.md|九部.md|十講.md|十二章.md|Zed.md",
		"一.md|2.md|abc.md",
		"一、緒論.md|Intro.md|一年之計.md",
		"Go Array.md|Go CGO.md|Go 零值設計.md",
		"Zed.md|第二名.md|第十名.md|第甲.md",
		"Alpha.md|Zed.md|一a.md|一單位.md|一年之計.md|三國演義.md|零值設計.md",
		"1.md|a.md|٢.md|２.md",
		"index.md|readme.md|TODO.md|Zed.md",
		"README.md|Readme.md|readme.md",
		"Untitled|Untitled.md|Untitled.txt|Untitled 2.md",
		"Untitled/first.md|Untitled.md/first.md|Untitled 2/first.md",
		"Writing/Kafka.md|Writing-old/Legacy.md",
		"a/b.md|A/z.md",
		"Part1/b.md|Part01/z.md",
		"same.X2|same.x2|same.X10",
		"part a.md|part-a.md|part_a.md",
		"ςa.md|σb.md|Σz.md",
		"A|a/b.md",
	} {
		want := strings.Split(list, "|")
		got := slices.Clone(want)
		slices.Reverse(got)
		slices.SortFunc(got, ComparePaths)
		if !slices.Equal(got, want) {
			t.Errorf("sorted %q, want %q", got, want)
		}
	}
}

// A comparison that goes round in a circle sorts one folder two ways.
func TestComparePathsIsAnOrder(t *testing.T) {
	t.Parallel()
	paths := []string{
		"第一課.md", "第1課.md", "第01課.md", "abc", "", "十", "十十", "百",
		"一期一會.md", "2.md", "A/z.md", "a/b.md", "\u212a.md", "k.md", "K.md",
		"Σ.md", "ς.md", "σ.md", "Part01/z.md", "Part1/b.md", "a/", "a", "a\xff", "a\uFFFD",
		"一、緒論.md", "零值設計.md", "第三課.md", "三國.md", "一單元.md", "一單位.md", "Go 零.md", "Go 零值.md",
	}
	for _, a := range paths {
		for _, b := range paths {
			ab := ComparePaths(a, b)
			if ab != -ComparePaths(b, a) || (a == b) != (ab == 0) {
				t.Errorf("ComparePaths(%q, %q) = %d and %d the other way round", a, b, ab, ComparePaths(b, a))
			}
			for _, c := range paths {
				if ab < 0 && ComparePaths(b, c) < 0 && ComparePaths(a, c) >= 0 {
					t.Errorf("%q comes before %q and that before %q, which comes before the first", a, b, c)
				}
			}
		}
	}
}
