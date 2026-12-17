// Package noexit запрещает прямой вызов os.Exit в функции main пакета main.
package noexit

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// Analyzer обнаруживает прямые вызовы os.Exit в точке входа программы.
// Идентификация по go/types учитывает псевдонимы и точечный импорт os,
// не принимая одноимённые пользовательские функции или методы за os.Exit.
var Analyzer = &analysis.Analyzer{
	Name: "noexit",
	Doc:  "noexit: prohibit direct os.Exit calls in main.main",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	if pass.Pkg.Name() != "main" {
		return nil, nil
	}
	for _, file := range pass.Files {
		// Generated test entry points call os.Exit to report the test result.
		if ast.IsGenerated(file) {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != "main" || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				// A function literal has its own body, not a direct call in main.
				if _, ok := node.(*ast.FuncLit); ok {
					return false
				}
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				fun := call.Fun
				for {
					paren, ok := fun.(*ast.ParenExpr)
					if !ok {
						break
					}
					fun = paren.X
				}
				var object types.Object
				switch expr := fun.(type) {
				case *ast.SelectorExpr:
					object = pass.TypesInfo.Uses[expr.Sel]
				case *ast.Ident:
					object = pass.TypesInfo.Uses[expr]
				}
				target, ok := object.(*types.Func)
				if ok && target.Pkg() != nil && target.Pkg().Path() == "os" && target.Name() == "Exit" {
					pass.Reportf(call.Pos(), "direct call to os.Exit in main.main is forbidden")
				}
				return true
			})
		}
	}
	return nil, nil
}
