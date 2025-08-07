package toolstruct

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
)

// FunctionAnalysis 存储函数分析结果
type FunctionAnalysis struct {
	Name       string
	Parameters []ParameterInfo
	Returns    []string
	// 函数内的参数使用情况
	ParamUsage map[string][]UsageInfo
}

type ParameterInfo struct {
	Name string
	Type string
}

type UsageInfo struct {
	Line    int    // 使用的行号
	Context string // 使用上下文
	Usage   string // 使用方式（读取/写入/传递等）
}

func analyzeFunctionParameters(filename string, targetFunc string) (*FunctionAnalysis, error) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filename, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	var analysis *FunctionAnalysis

	ast.Inspect(node, func(n ast.Node) bool {
		// 查找方法声明
		methodDecl, ok := n.(*ast.FuncDecl)
		if !ok {
			return true
		}

		// 检查是否是目标函数
		if methodDecl.Name.Name != targetFunc {
			return true
		}

		analysis = &FunctionAnalysis{
			Name:       targetFunc,
			Parameters: make([]ParameterInfo, 0),
			Returns:    make([]string, 0),
			ParamUsage: make(map[string][]UsageInfo),
		}

		// 分析参数
		if methodDecl.Type.Params != nil {
			for _, param := range methodDecl.Type.Params.List {
				paramType := types.ExprString(param.Type)
				for _, name := range param.Names {
					analysis.Parameters = append(analysis.Parameters, ParameterInfo{
						Name: name.Name,
						Type: paramType,
					})
				}
			}
		}

		// 分析函数体中的参数使用
		ast.Inspect(methodDecl.Body, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.SelectorExpr:
				// 分析参数的方法调用
				if ident, ok := node.X.(*ast.Ident); ok {
					for _, param := range analysis.Parameters {
						if param.Name == ident.Name {
							analysis.ParamUsage[param.Name] = append(analysis.ParamUsage[param.Name], UsageInfo{
								Line:    fset.Position(node.Pos()).Line,
								Context: fmt.Sprintf("%s.%s", ident.Name, node.Sel.Name),
								Usage:   "method_call",
							})
						}
					}
				}
			case *ast.AssignStmt:
				// 分析赋值语句
				for i, rhs := range node.Rhs {
					lhs := node.Lhs[i]
					// 分别处理左值和右值
					leftStr := types.ExprString(lhs)
					rightStr := types.ExprString(rhs)
					// 检查每个参数是否在赋值语句中使用
					for _, param := range analysis.Parameters {
						// 检查参数是否在左值或右值中使用
						if containsIdentifier(lhs, param.Name) || containsIdentifier(rhs, param.Name) {
							analysis.ParamUsage[param.Name] = append(analysis.ParamUsage[param.Name], UsageInfo{
								Line:    fset.Position(node.Pos()).Line,
								Context: fmt.Sprintf("assignment: %s = %s", leftStr, rightStr),
								Usage:   "assignment",
							})
						}
					}
				}
			}
			return true
		})

		return false
	})

	return analysis, nil
}

// containsIdentifier 检查一个表达式中是否包含指定的标识符
func containsIdentifier(expr ast.Expr, name string) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok {
			if ident.Name == name {
				found = true
				return false
			}
		}
		return true
	})
	return found
}
