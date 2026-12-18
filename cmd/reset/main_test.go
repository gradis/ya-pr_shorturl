package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGenerator(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/resettest\n\ngo 1.26\n")
	if err := os.Mkdir(filepath.Join(dir, "model"), 0755); err != nil {
		t.Fatal(err)
	}
	write("model/data.go", `package model
 type List []string
 type P *P
 type Numbers []int
 // generate:reset
 type Buffer[T ~[]int] struct {
 Items T
 Link P
 N int
 }
 type plain struct{ N int }
 // generate:reset
 type child struct{ S string }
 type (
 // generate:reset
 Data[T any] struct {
 N int
 Flag bool
 P **string
 Items List
 M map[int]string
 Child *child
 Value child
 Next *Data[T]
 Other plain
 Extra T
 }
 )
 `)
	write("model/data_test.go", `package model
 import "testing"
 func TestBuffer(t *testing.T) {
 var b Buffer[Numbers]
 b.Reset()
 if b.Items != nil || b.Link != nil { t.Fatal("nil fields changed") }
 items := make(Numbers, 2, 8)
 b.Items = items
 b.Link = &b.Link
 b.N = 1
 b.Reset()
 if len(b.Items) != 0 || cap(b.Items) != cap(items) || &b.Items[:1][0] != &items[0] {
 t.Fatal("slice storage was lost")
 }
 if b.Link != &b.Link || b.N != 0 { t.Fatal("unexpected pointer or scalar") }
 }
 func TestReset(t *testing.T){
 s:="hello"; p:=&s
 items:=List{"a","b"}; m:=map[int]string{1:"a"}
 d:=Data[int]{N:1,Flag:true,P:&p,Items:items,M:m,Child:&child{"a"},Value:child{"b"},Other:plain{2},Extra:5}
 d.Reset()
 if d.N!=0 || d.Flag || d.P!=&p || p!=&s || s!="" || len(d.Items)!=0 || &d.Items[:1][0]!=&items[0] || len(m)!=0 || d.M==nil || d.Child.S!="" || d.Value.S!="" || d.Other.N!=2 || d.Extra!=0 { t.Fatal(d) }
 d.Next.Reset()
 }`)
	for range 2 {
		if err := generate(dir); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	write("model/data.go", "package model\n")
	if err := generate(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "model/reset.gen.go")); !os.IsNotExist(err) {
		t.Fatal("obsolete generated file remains")
	}
}

func TestProtectHandwrittenFile(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{"go.mod": "module example.org/test\n\ngo 1.26\n", "reset.gen.go": "package test\n// generate:reset\ntype Data struct{}"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := generate(dir); err == nil {
		t.Fatal("expected an error for a handwritten file")
	}
}
