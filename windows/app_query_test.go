package main

import (
	"fmt"
	"testing"
)

func TestCatalogQueryFiltersBeforePagination(t *testing.T) {
	rows := make([]RouteApp, 0, 404)
	for i := 0; i < 403; i++ {
		rows = append(rows, RouteApp{Name: fmt.Sprintf("Application %03d", i), Path: fmt.Sprintf(`C:\Games\a%03d.exe`, i)})
	}
	rows = append(rows, RouteApp{Name: "Late Discord", Path: `C:\Games\late.exe`, Running: true})
	p := appPagedQuery(rows, nil, "", "dIsCoRd", 0, 20)
	if p.Total != 1 || len(p.Apps) != 1 || p.Apps[0].Name != "Late Discord" {
		t.Fatalf("%+v", p)
	}
	p = appPagedQuery(rows, nil, "", "application", 20, 10)
	if p.Total != 403 || len(p.Apps) != 10 || p.Apps[0].Name != "Application 020" {
		t.Fatalf("%+v", p)
	}
}
