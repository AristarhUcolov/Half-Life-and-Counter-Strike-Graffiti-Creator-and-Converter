package games

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLibraryPaths(t *testing.T) {
	modern := `"libraryfolders"
{
	"0"
	{
		"path"		"C:\\Program Files (x86)\\Steam"
		"apps" { "10" "1" "70" "2" }
	}
	"1"
	{
		"path"		"D:\\SteamLibrary"
	}
}`
	got := libraryPaths([]byte(modern))
	want := []string{`C:\Program Files (x86)\Steam`, `D:\SteamLibrary`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("modern: %q", got)
	}
	old := `"LibraryFolders"
{
	"TimeNextStatsReport"	"1234"
	"ContentStatsID"	"-42"
	"1"	"E:\\Games\\Steam"
}`
	if got := libraryPaths([]byte(old)); !reflect.DeepEqual(got, []string{`E:\Games\Steam`}) {
		t.Fatalf("old: %q", got)
	}
}

func makeGame(t *testing.T) string {
	root := t.TempDir()
	for _, m := range []string{"valve", "cstrike", "mymod"} {
		os.MkdirAll(filepath.Join(root, m), 0o755)
		game := "Something"
		if m == "mymod" {
			game = "My Cool Mod"
		}
		os.WriteFile(filepath.Join(root, m, "liblist.gam"), []byte("// comment\ngame \""+game+"\"\n"), 0o644)
	}
	os.MkdirAll(filepath.Join(root, "cstrike_downloads"), 0o755)
	return root
}

func TestScanRoot(t *testing.T) {
	root := makeGame(t)
	inst, ok := ScanRoot(root)
	if !ok || len(inst.Mods) != 3 {
		t.Fatalf("scan: %+v", inst)
	}
	if inst.Mods[0].Dir != "cstrike" || inst.Mods[1].Dir != "valve" || inst.Mods[2].Name != "My Cool Mod" {
		t.Fatalf("order/names: %+v", inst.Mods)
	}
	// A mod folder selects its parent.
	inst2, ok := ScanRoot(filepath.Join(root, "valve"))
	if !ok || inst2.Root != inst.Root {
		t.Fatalf("mod folder: %+v", inst2)
	}
	insts := Detect([]string{root, filepath.Join(root, "cstrike")})
	n := 0
	for _, i := range insts {
		if canonical(i.Root) == canonical(root) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("custom root found %d times", n)
	}
}

func TestInstall(t *testing.T) {
	root := makeGame(t)
	mod := filepath.Join(root, "cstrike")
	if err := InstallSpray(filepath.Join(root, "nope"), []byte("x"), InstallOptions{}); err != ErrNotMod {
		t.Fatalf("want ErrNotMod, got %v", err)
	}
	if err := InstallSpray(mod, []byte("first"), InstallOptions{ReadOnly: true, Backup: true}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(mod, SprayFile)
	if !IsReadOnly(p) {
		t.Fatal("not read-only")
	}
	if err := InstallSpray(mod, []byte("second"), InstallOptions{ReadOnly: true, Backup: true}); err != nil {
		t.Fatalf("overwrite read-only: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(mod, BackupFile)); string(b) != "first" {
		t.Fatalf("backup = %q", b)
	}
	if err := RestoreBackup(mod, false); err != nil {
		t.Fatal(err)
	}
	cur, _ := os.ReadFile(p)
	bak, _ := os.ReadFile(filepath.Join(mod, BackupFile))
	if string(cur) != "first" || string(bak) != "second" || IsReadOnly(p) {
		t.Fatalf("restore swap failed: %q %q", cur, bak)
	}
	st, _ := ReadSprayStatus(mod)
	if !st.Exists || st.Valid || !st.HasBackup || st.ErrorCode != "not_wad3" {
		t.Fatalf("status: %+v", st)
	}
	entries, _ := os.ReadDir(mod)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporary file left: %s", e.Name())
		}
	}
}

func TestCfg(t *testing.T) {
	mod := filepath.Join(makeGame(t), "cstrike")
	cfg := "// generated\r\nbind \"t\" \"impulse 201\"\r\nbind \"F\" \"impulse 201\"\r\ncl_allowupload \"0\"\r\ncl_logofile \"lambda\"\r\n"
	os.WriteFile(filepath.Join(mod, ConfigFile), []byte(cfg), 0o644)
	c := ReadCfg(mod)
	if !c.Found || c.AllowUpload != "0" || c.LogoFile != "lambda" || !reflect.DeepEqual(c.SprayKeys, []string{"T", "F"}) {
		t.Fatalf("cfg: %+v", c)
	}
	if err := SetCvar(mod, "cl_allowupload", "1"); err != nil {
		t.Fatal(err)
	}
	if err := SetCvar(mod, "cl_allowdownload", "1"); err != nil {
		t.Fatal(err)
	}
	c = ReadCfg(mod)
	if c.AllowUpload != "1" || c.AllowDownload != "1" {
		t.Fatalf("after set: %+v", c)
	}
	data, _ := os.ReadFile(filepath.Join(mod, ConfigFile))
	if strings.Count(string(data), "cl_allowupload") != 1 || !strings.Contains(string(data), "\r\n") {
		t.Fatalf("bad rewrite: %q", data)
	}
}

func TestDetectSystem(t *testing.T) {
	// Smoke test against the real machine: must not panic.
	for _, inst := range Detect(nil) {
		t.Logf("%s (%s): %d mods", inst.Root, inst.Source, len(inst.Mods))
	}
	t.Logf("running: %v", RunningGames())
}
