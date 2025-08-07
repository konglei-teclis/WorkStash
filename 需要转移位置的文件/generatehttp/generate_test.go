package main

import (
	"fmt"
	"testing"

	"generatehttp/toolstruct"
)

func Test_CleanGoFiled(t *testing.T) {
	t.Run("map[string][]progressiondto.Mission", func(t *testing.T) {
		x := "map[string][]progressiondto.Mission"
		x = toolstruct.CleanGoType(x)
		fmt.Println(x)
	})
}

func Test_GetGoFiled(t *testing.T) {
	t.Run("Get ", func(t *testing.T) {
		x := "map[pkg.Key]*[]other.Value"
		xList := toolstruct.ExtractPackageTypes(x)
		fmt.Println(xList)
	})
}
