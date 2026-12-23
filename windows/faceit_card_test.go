package main

import (
	"reflect"
	"testing"
)

func TestFaceitCompanionSavedRuleIdentity(t *testing.T) {
	local := `C:\Users\Alice\AppData\Local`
	for _, tc := range []struct {
		path string
		want bool
	}{
		{local + `\FACEIT\FACEIT.exe`, true},
		{local + `\Programs\FaceIt\app-2.11.5\FACEIT.exe`, true},
		{local + `\FACEIT\app-2.10.0\FACEIT.exe`, true},
		{`C:\Downloads\FACEIT.exe`, false},
		{`C:\Users\Bob\AppData\Local\FACEIT\FACEIT.exe`, false},
		{local + `\FACEIT\app-unknown\FACEIT.exe`, false},
		{local + `\FACEIT\bin\QtWebEngineProcess.exe`, false},
		{local + `\FACEIT AC\FACEIT.exe`, false},
		{local + `\FACEIT\FACEITService.exe`, false},
	} {
		c := Settings{Rules: []Rule{{Host: "faceit.com", Subdomains: true}}, DirectApps: []string{tc.path}}
		if got := c.faceitAppSelected(local); got != tc.want {
			t.Errorf("%s: want %v", tc.path, tc.want)
		}
		if c.faceitAppSelected("") {
			t.Errorf("%s: unknown OS home accepted", tc.path)
		}
	}
}

func TestFaceitCompanionPersistsUserChoicesOnly(t *testing.T) {
	local := `C:\Users\Alice\AppData\Local`
	client := local + `\FACEIT\FACEIT.exe`
	rules := []Rule{{Host: "faceit.com", Subdomains: true}, {Host: "my.example"}}
	c := configDefaults()
	c.Rules = rules
	a := &application{data: t.TempDir(), cfg: c, router: newRelay()}
	defer a.router.shutdown()
	for _, want := range []bool{false, true, false} {
		if a.config().faceitAppSelected(local) != want {
			if err := a.toggleApp(client); err != nil {
				t.Fatal(err)
			}
		} else if err := saveSettings(a.data, a.config()); err != nil {
			t.Fatal(err)
		}
		reopened, err := loadSettings(a.data)
		if err != nil || reopened.faceitAppSelected(local) != want || !reflect.DeepEqual(reopened.Rules, rules) {
			t.Fatalf("selected=%v persisted=%+v err=%v", want, reopened, err)
		}
	}
	// Pre-exclusion schemas meant the opposite. Migration must not opt such an app in.
	c.Schema = 1
	c.DirectApps = []string{client}
	if err := saveSettings(a.data, c); err != nil {
		t.Fatal(err)
	}
	migrated, err := loadSettings(a.data)
	if err != nil || migrated.faceitAppSelected(local) || len(migrated.Rules) != 0 {
		t.Fatalf("old schema: %+v %v", migrated, err)
	}
}
