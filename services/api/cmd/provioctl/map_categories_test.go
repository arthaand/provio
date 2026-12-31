package main

import (
	"context"
	"testing"
)

func testTree() shopeeTree {
	t := shopeeTree{byID: map[string]shopeeNode{}, children: map[string][]shopeeNode{}}
	for _, n := range []shopeeNode{
		{id: "1", name: "Perlengkapan Rumah", path: "Perlengkapan Rumah"},
		{id: "2", parent: "1", name: "Perlengkapan Dapur", path: "Perlengkapan Rumah > Perlengkapan Dapur"},
		{id: "3", parent: "2", name: "Spatula & Capitan", path: "Perlengkapan Rumah > Perlengkapan Dapur > Spatula & Capitan", leaf: true},
		{id: "4", parent: "2", name: "Perlengkapan Dapur Lainnya", path: "Perlengkapan Rumah > Perlengkapan Dapur > Perlengkapan Dapur Lainnya", leaf: true},
		{id: "5", parent: "1", name: "Sprei, Sarung Bantal", path: "Perlengkapan Rumah > Sprei, Sarung Bantal", leaf: true},
		{id: "6", parent: "1", name: "Alat Pertukangan", path: "Perlengkapan Rumah > Alat Pertukangan"},
		{id: "7", parent: "6", name: "Perkakas Lainnya", path: "Perlengkapan Rumah > Alat Pertukangan > Perkakas Lainnya", leaf: true},
	} {
		t.byID[n.id] = n
		t.children[n.parent] = append(t.children[n.parent], n)
		if n.leaf {
			t.leaves = append(t.leaves, n)
		}
	}
	return t
}

func TestPickShopeeCategory(t *testing.T) {
	tree := testTree()
	rec := func(id int64) func(string) int64 { return func(string) int64 { return id } }
	cases := []struct {
		name, parent string
		recommended  int64
		want         string
	}{
		{"Peralatan Dapur", "Rumah Tangga & Dapur", 3, "4"},  // too specific → the parent's "Lainnya"
		{"Sprei & Bedcover", "Rumah Tangga & Dapur", 5, "5"}, // the name matches → keep it
		{"Alat Pertukangan", "Rumah Tangga & Dapur", 3, "7"}, // wrong branch → text match
		{"Tidak Ada", "", 0, ""},
	}
	for _, c := range cases {
		if got, _ := pickShopeeCategory(context.Background(), c.name, c.parent, rec(c.recommended), tree); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
