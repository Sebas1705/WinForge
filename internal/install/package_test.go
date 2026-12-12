package install_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Sebas1705/WinForge/catalogdata"
	"github.com/Sebas1705/WinForge/internal/catalog"
	"github.com/Sebas1705/WinForge/internal/install"
)

func TestPackageStepArgs(t *testing.T) {
	base := []string{"install", "--id", "Some.Tool", "--exact", "--source", "winget", "--silent",
		"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
	if got := install.WingetPackageArgs("Some.Tool", ""); !reflect.DeepEqual(got, base) {
		t.Errorf("args = %v", got)
	}
	want := append(append([]string{}, base...), "--version", "1.2.3")
	if got := install.WingetPackageArgs("Some.Tool", "1.2.3"); !reflect.DeepEqual(got, want) {
		t.Errorf("args with a version = %v", got)
	}
}

func TestBuildPackagePlanRefusesOptionsAndShellText(t *testing.T) {
	plan, err := install.BuildPackagePlan([]install.PackageRef{{ID: "Some.Tool", Version: "1.2.3"}, {ID: "Other-Pkg_1"}})
	if err != nil || len(plan.Steps) != 2 || plan.Steps[0].Kind != install.StepPackage || plan.Steps[0].Version != "1.2.3" {
		t.Fatalf("plan = %+v, err = %v", plan, err)
	}
	for _, bad := range []install.PackageRef{
		{ID: "--source evil"}, {ID: "-x"}, {ID: "a b"}, {ID: "a;b"}, {ID: "a&b"}, {ID: ""}, {ID: "a\nb"},
		{ID: "Some.Tool", Version: "--force"}, {ID: "Some.Tool", Version: "1 2"}, {ID: strings.Repeat("a", 200)},
	} {
		if _, err := install.BuildPackagePlan([]install.PackageRef{bad}); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

func TestRunPlanRunsAPackageThroughWinget(t *testing.T) {
	cat, _ := catalog.Load(catalogdata.FS)
	plan, _ := install.BuildPackagePlan([]install.PackageRef{{ID: "Some.Tool", Version: "2.0"}})
	ex := &fakeExec{}
	var statuses []install.Status
	failed := install.Run(context.Background(), cat, plan, ex, func(e install.Event) { statuses = append(statuses, e.Status) })
	if len(failed) != 0 || len(ex.calls) != 1 || !strings.HasPrefix(ex.calls[0], "winget install --id Some.Tool --exact") || !strings.Contains(ex.calls[0], "--version 2.0") {
		t.Fatalf("failed = %v, calls = %v", failed, ex.calls)
	}
	if statuses[len(statuses)-1] != install.StatusOK {
		t.Errorf("statuses = %v", statuses)
	}
}

func TestWingetDone(t *testing.T) {
	for code, want := range map[int]bool{0: true, 3010: true, 0x8A150061: true, 0x8A15002B: true, 1: false, 0x8A150049: false} {
		if got := install.WingetDone(code); got != want {
			t.Errorf("WingetDone(%#x) = %v", code, got)
		}
	}
}
