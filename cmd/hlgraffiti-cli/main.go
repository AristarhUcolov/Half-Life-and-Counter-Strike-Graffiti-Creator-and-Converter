// Command hlgraffiti-cli makes sprays for Half-Life, Counter-Strike and other
// GoldSrc games and installs them, without a window. Run it without
// arguments for help.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"hlgraffiti/internal/config"
	"hlgraffiti/internal/games"
	"hlgraffiti/internal/hpak"
	"hlgraffiti/internal/i18n"
	"hlgraffiti/internal/imageio"
	"hlgraffiti/internal/spray"
	"hlgraffiti/internal/version"
	"hlgraffiti/internal/wad"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// errReported means that the problem was already printed.
var errReported = errors.New("reported")

type cli struct {
	lang      string
	out, errw io.Writer
	cfg       *config.Config
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg := config.Load()
	lang, args := language(args, cfg)
	c := &cli{lang: lang, out: stdout, errw: stderr, cfg: cfg}
	if len(args) == 0 {
		c.usage()
		return 0
	}
	cmd, rest := strings.ToLower(args[0]), args[1:]
	var err error
	switch cmd {
	case "help", "-h", "-help", "--help", "/?":
		c.usage()
		return 0
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, version.String())
		return 0
	case "convert":
		err = c.convert(rest)
	case "install":
		err = c.install(rest)
	case "games":
		err = c.listGames(rest)
	case "info":
		err = c.info(rest)
	case "extract":
		err = c.extract(rest)
	case "lock", "unlock":
		err = c.lock(rest, cmd == "lock")
	case "restore":
		err = c.restore(rest)
	default:
		fmt.Fprintln(stderr, c.t("cli.unknown", args[0]))
		return 2
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errReported):
		return 1
	}
	fmt.Fprintln(stderr, c.describe(err))
	return 1
}

// language picks --lang, then the language chosen in the app, then the
// language of the system. It returns the arguments without --lang.
func language(args []string, cfg *config.Config) (string, []string) {
	lang := ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || name != "lang" {
			rest = append(rest, a)
			continue
		}
		if !hasValue && i+1 < len(args) {
			i++
			value = args[i]
		}
		lang = value
	}
	switch {
	case lang != "":
	case cfg.Language != "":
		lang = cfg.Language
	default:
		lang = i18n.Detect()
	}
	return i18n.Supported(lang), rest
}

func (c *cli) t(key string, args ...any) string { return i18n.T(c.lang, key, args...) }

func (c *cli) say(key string, args ...any) { fmt.Fprintln(c.out, c.t(key, args...)) }

func (c *cli) complain(key string, args ...any) { fmt.Fprintln(c.errw, c.t(key, args...)) }

// fail returns a translated error.
func (c *cli) fail(key string, args ...any) error { return errors.New(c.t(key, args...)) }

func (c *cli) usage() { fmt.Fprintln(c.out, c.t("cli.usage", version.String())) }

func (c *cli) describe(err error) string {
	var ve *wad.ValidationError
	var pe *fs.PathError
	switch {
	case errors.As(err, &ve):
		return c.t("err.wad." + ve.Code)
	case errors.Is(err, imageio.ErrTooLarge):
		return c.t("err.tooLarge")
	case errors.Is(err, imageio.ErrUnsupported):
		return c.t("err.image")
	case errors.Is(err, spray.ErrEmpty):
		return c.t("err.empty")
	case errors.Is(err, games.ErrNotMod):
		return c.t("err.notMod")
	case errors.Is(err, fs.ErrPermission) && errors.As(err, &pe):
		return c.t("err.access", pe.Path)
	}
	return err.Error()
}

// ---------------------------------------------------------------- flags

type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }

func (l *listFlag) Set(v string) error {
	*l = append(*l, v)
	return nil
}

func newFlags(name string) *flag.FlagSet {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	return set
}

// parse reads the flags wherever they are among the other arguments.
func (c *cli) parse(set *flag.FlagSet, args []string) ([]string, error) {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		name, _, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if f := set.Lookup(name); f != nil && !hasValue && !isBool(f) && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	if err := set.Parse(flags); err != nil {
		return nil, err
	}
	return pos, nil
}

func isBool(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

type imageFlags struct {
	o                         spray.Options
	mode, fit, dither, source string
	size, removeBG, tint      string
	large, noTrim, pixel      bool
	frame                     int
}

func addImageFlags(set *flag.FlagSet) *imageFlags {
	f := &imageFlags{o: spray.DefaultOptions()}
	set.StringVar(&f.mode, "mode", f.o.Mode, "")
	set.StringVar(&f.size, "size", "auto", "")
	set.BoolVar(&f.large, "large", false, "")
	set.StringVar(&f.fit, "fit", f.o.Fit, "")
	set.Float64Var(&f.o.Zoom, "zoom", f.o.Zoom, "")
	set.IntVar(&f.o.Rotate, "rotate", 0, "")
	set.BoolVar(&f.o.FlipH, "flip-h", false, "")
	set.BoolVar(&f.o.FlipV, "flip-v", false, "")
	set.BoolVar(&f.noTrim, "no-trim", false, "")
	set.BoolVar(&f.pixel, "pixel", false, "")
	set.StringVar(&f.removeBG, "remove-bg", "off", "")
	set.IntVar(&f.o.BGTolerance, "tolerance", f.o.BGTolerance, "")
	set.IntVar(&f.o.Colors, "colors", f.o.Colors, "")
	set.StringVar(&f.dither, "dither", f.o.Dither, "")
	set.StringVar(&f.tint, "tint", f.o.Tint, "")
	set.StringVar(&f.source, "source", f.o.GradientSource, "")
	set.Float64Var(&f.o.Brightness, "brightness", 0, "")
	set.Float64Var(&f.o.Contrast, "contrast", 0, "")
	set.Float64Var(&f.o.Saturation, "saturation", 0, "")
	set.Float64Var(&f.o.Gamma, "gamma", 1, "")
	set.IntVar(&f.frame, "frame", 1, "")
	return f
}

func (c *cli) options(f *imageFlags) (spray.Options, error) {
	o := f.o
	choose := func(name, v string, allowed ...string) (string, error) {
		v = strings.ToLower(strings.TrimSpace(v))
		if !slices.Contains(allowed, v) {
			return "", c.fail("cli.badValue", "--"+name, v)
		}
		return v, nil
	}
	var err error
	if o.Mode, err = choose("mode", f.mode, spray.ModeColor, spray.ModeGradient); err != nil {
		return o, err
	}
	if o.Fit, err = choose("fit", f.fit, "fit", "fill", "stretch"); err != nil {
		return o, err
	}
	if o.Dither, err = choose("dither", f.dither, "floyd", "atkinson", "bayer", "none"); err != nil {
		return o, err
	}
	if o.GradientSource, err = choose("source", f.source, "auto", "dark", "light", "alpha"); err != nil {
		return o, err
	}
	if f.large {
		o.SizeLimit = spray.LimitLarge
	}
	if s := strings.ToLower(strings.TrimSpace(f.size)); s != "" && s != "auto" {
		ws, hs, ok := strings.Cut(strings.NewReplacer("×", "x", "*", "x").Replace(s), "x")
		w, err1 := strconv.Atoi(ws)
		h, err2 := strconv.Atoi(hs)
		if !ok || err1 != nil || err2 != nil || w < 1 || h < 1 || w > wad.MaxSpraySide || h > wad.MaxSpraySide {
			return o, c.fail("cli.badValue", "--size", f.size)
		}
		o.Width, o.Height = w, h
		if w*h > wad.ClassicMaxPixels {
			o.SizeLimit = spray.LimitLarge // asking for a big size means it
		}
	}
	if o.Rotate%90 != 0 {
		return o, c.fail("cli.badValue", "--rotate", o.Rotate)
	}
	o.Trim = !f.noTrim
	if f.pixel {
		o.Resample = "pixel"
	}
	switch bg := strings.ToLower(strings.TrimSpace(f.removeBG)); bg {
	case "", "off", "no", "none":
		o.RemoveBG = "off"
	case "auto":
		o.RemoveBG = "auto"
	default:
		if _, ok := spray.ParseHex(bg); !ok {
			return o, c.fail("cli.badValue", "--remove-bg", f.removeBG)
		}
		o.RemoveBG, o.BGColor = "color", "#"+strings.TrimPrefix(bg, "#")
	}
	if _, ok := spray.ParseHex(f.tint); !ok {
		return o, c.fail("cli.badValue", "--tint", f.tint)
	}
	o.Tint = "#" + strings.TrimPrefix(strings.TrimSpace(f.tint), "#")
	return o, nil
}

// ---------------------------------------------------------------- making sprays

// sprayFile is a spray ready to be saved or installed.
type sprayFile struct {
	data     []byte
	tex      *wad.MipTex
	warnings []string
}

// makeSpray turns a file into a spray. Unless convert is set, a file that
// already is a valid spray is used as it is.
func (c *cli) makeSpray(path string, f *imageFlags, convert bool) (*sprayFile, error) {
	o, err := c.options(f)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !convert {
		if tex, err := wad.ValidateSpray(data); err == nil {
			return &sprayFile{data: data, tex: tex, warnings: wad.Lint(tex)}, nil
		}
	}
	src, err := imageio.Decode(data, path)
	if err != nil {
		return nil, err
	}
	frame := min(max(f.frame, 1), len(src.Frames)) - 1
	res, err := spray.NewConverter(src.Frames[frame].Image).Convert(o)
	if err != nil {
		return nil, err
	}
	return &sprayFile{data: res.WAD, tex: res.Tex, warnings: res.Warnings}, nil
}

func (c *cli) describeTex(t *wad.MipTex, size int) string {
	kind := c.t("pv.kindColor") + ", " + c.t("pv.colors", t.UsedColors())
	if t.Kind() == wad.KindGradient {
		kind = c.t("pv.kindGradient") + " " + spray.Hex(t.Palette[255])
	}
	return c.t("cli.spray", t.Width, t.Height, kind, fmtSize(size))
}

func fmtSize(n int) string {
	if n < 1024 {
		return strconv.Itoa(n) + " B"
	}
	return strconv.FormatFloat(float64(n)/1024, 'f', 1, 64) + " KB"
}

func (c *cli) warn(keys []string) {
	for _, k := range keys {
		c.complain("cli.warning", c.t(k))
	}
}

func (c *cli) savePNG(path string, t *wad.MipTex) error {
	if path == "" {
		return nil
	}
	if err := imageio.WritePNG(path, t.Image(0)); err != nil {
		return err
	}
	c.say("cli.saved", path)
	return nil
}

func (c *cli) convert(args []string) error {
	set := newFlags("convert")
	f := addImageFlags(set)
	out := set.String("out", games.SprayFile, "")
	set.StringVar(out, "o", games.SprayFile, "")
	pngPath := set.String("png", "", "")
	pos, err := c.parse(set, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return c.fail("cli.needFile")
	}
	s, err := c.makeSpray(pos[0], f, true)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, s.data, 0o644); err != nil {
		return err
	}
	c.say("cli.saved", *out)
	fmt.Fprintln(c.out, "  "+c.describeTex(s.tex, len(s.data)))
	c.warn(s.warnings)
	return c.savePNG(*pngPath, s.tex)
}

// ---------------------------------------------------------------- games

type target struct{ name, path string }

// targetFlags choose the mods to work on.
type targetFlags struct {
	mods    string
	gameDir listFlag
	noLock  bool
}

func addTargetFlags(set *flag.FlagSet) *targetFlags {
	t := &targetFlags{}
	set.StringVar(&t.mods, "mod", "", "")
	set.Var(&t.gameDir, "game", "")
	set.BoolVar(&t.noLock, "no-lock", false, "")
	return t
}

// targets finds the mods to work on. A mod folder given with --game is used
// as it is; game folders, given or found, are searched for the mods named
// with --mod (by default cstrike, or valve when there is no cstrike).
func (c *cli) targets(tf *targetFlags) ([]target, error) {
	var out []target
	var installs []games.Install
	for _, d := range tf.gameDir {
		d = filepath.Clean(strings.Trim(d, `"`))
		if games.IsMod(d) && tf.mods == "" {
			out = append(out, target{filepath.Base(d), d})
			continue
		}
		inst, ok := games.ScanRoot(d)
		if !ok {
			return nil, c.fail("games.notGame")
		}
		installs = append(installs, inst)
	}
	if len(tf.gameDir) > 0 && len(installs) == 0 {
		return out, nil
	}
	if len(installs) == 0 {
		installs = games.Detect(c.cfg.CustomRoots)
	}
	var all []games.Mod
	for _, inst := range installs {
		all = append(all, inst.Mods...)
	}
	if len(all) == 0 {
		return nil, c.fail("cli.noGames")
	}
	has := func(dir string) bool {
		return slices.ContainsFunc(all, func(m games.Mod) bool { return strings.EqualFold(m.Dir, dir) })
	}
	var want []string
	switch strings.ToLower(strings.TrimSpace(tf.mods)) {
	case "all":
	case "":
		want = []string{"valve"}
		if has("cstrike") {
			want = []string{"cstrike"}
		}
	default:
		for w := range strings.SplitSeq(tf.mods, ",") {
			if w = strings.TrimSpace(w); w == "" {
				continue
			}
			if !has(w) {
				var found []string
				for _, m := range all {
					if !slices.Contains(found, m.Dir) {
						found = append(found, m.Dir)
					}
				}
				return nil, c.fail("cli.noMod", w, strings.Join(found, ", "))
			}
			want = append(want, w)
		}
	}
	for _, m := range all {
		if want == nil || slices.ContainsFunc(want, func(w string) bool { return strings.EqualFold(w, m.Dir) }) {
			out = append(out, target{m.Name, m.Path})
		}
	}
	if len(out) == 0 {
		return nil, c.fail("cli.noGames")
	}
	return out, nil
}

func (c *cli) install(args []string) error {
	set := newFlags("install")
	f := addImageFlags(set)
	tf := addTargetFlags(set)
	noBackup := set.Bool("no-backup", false, "")
	pngPath := set.String("png", "", "")
	pos, err := c.parse(set, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return c.fail("cli.needFile")
	}
	targets, err := c.targets(tf)
	if err != nil {
		return err
	}
	s, err := c.makeSpray(pos[0], f, false)
	if err != nil {
		return err
	}
	fmt.Fprintln(c.out, c.describeTex(s.tex, len(s.data)))
	c.warn(s.warnings)
	failed := false
	for _, t := range targets {
		err := games.InstallSpray(t.path, s.data, games.InstallOptions{ReadOnly: !tf.noLock, Backup: !*noBackup})
		if err != nil {
			failed = true
			c.complain("cli.installFailed", t.name, c.describe(err))
			continue
		}
		c.say("cli.installed", t.name, t.path)
	}
	if running := games.RunningGames(); len(running) > 0 {
		c.say("cli.running", strings.Join(running, ", "))
	}
	if err := c.savePNG(*pngPath, s.tex); err != nil {
		return err
	}
	if failed {
		return errReported
	}
	return nil
}

func (c *cli) listGames(args []string) error {
	if _, err := c.parse(newFlags("games"), args); err != nil {
		return err
	}
	installs := games.Detect(c.cfg.CustomRoots)
	if len(installs) == 0 {
		return c.fail("cli.noGames")
	}
	for i, inst := range installs {
		if i > 0 {
			fmt.Fprintln(c.out)
		}
		fmt.Fprintf(c.out, "%s · %s\n  %s\n", inst.Name, c.t("games.source."+inst.Source), inst.Root)
		for _, m := range inst.Mods {
			st, tex := games.ReadSprayStatus(m.Path)
			var info []string
			switch {
			case tex != nil && st.Valid:
				info = append(info, c.describeTex(tex, int(st.Size)))
				if st.ReadOnly {
					info = append(info, c.t("games.locked"))
				} else {
					info = append(info, c.t("games.unlocked"))
				}
			case st.Exists:
				info = append(info, c.t("games.invalidSpray", c.t("err.wad."+st.ErrorCode)))
			default:
				info = append(info, c.t("games.noSpray"))
			}
			if cfg := games.ReadCfg(m.Path); cfg.Found && cfg.AllowUpload == "0" {
				info = append(info, c.t("cli.cfgUpload"))
			}
			fmt.Fprintf(c.out, "  %-10s %-26s %s\n", m.Dir, m.Name, strings.Join(info, " · "))
		}
	}
	if running := games.RunningGames(); len(running) > 0 {
		fmt.Fprintln(c.out)
		c.say("games.running", strings.Join(running, ", "))
	}
	return nil
}

// ---------------------------------------------------------------- files

func (c *cli) info(args []string) error {
	pos, err := c.parse(newFlags("info"), args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return c.fail("cli.needFile")
	}
	var failed error
	for _, p := range pos {
		if err := c.infoFile(p); err != nil {
			fmt.Fprintln(c.errw, filepath.Base(p)+":", c.describe(err))
			failed = errReported
		}
	}
	return failed
}

func (c *cli) infoFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	switch {
	case hpak.IsHPAK(data):
		sprays, err := hpak.Sprays(data)
		if err != nil {
			return c.fail("err.viewerFile")
		}
		c.say("cli.hpak", name, len(sprays))
		for _, s := range sprays {
			fmt.Fprintf(c.out, "  %s  %s\n", s.ID(), c.describeTex(s.Tex, int(s.Entry.Length)))
		}
	case wad.IsWAD(data):
		tex, verr := wad.ValidateSpray(data)
		if verr == nil {
			fmt.Fprintf(c.out, "%s: %s\n", name, c.describeTex(tex, len(data)))
			c.say("cli.valid")
			c.warn(wad.Lint(tex))
			return nil
		}
		texs, err := wad.ReadTextures(data)
		if err != nil {
			return err
		}
		c.say("cli.textures", name, len(texs))
		for _, t := range texs {
			fmt.Fprintf(c.out, "  %-16s %d×%d\n", t.Name, t.Tex.Width, t.Tex.Height)
		}
		c.say("cli.invalid", c.describe(verr))
	default:
		src, err := imageio.Decode(data, path)
		if err != nil {
			return err
		}
		b := src.Frames[0].Image.Bounds()
		fmt.Fprintf(c.out, "%s: %s\n", name, c.t("src.info", b.Dx(), b.Dy(), src.Format))
	}
	return nil
}

func (c *cli) extract(args []string) error {
	set := newFlags("extract")
	out := set.String("out", ".", "")
	set.StringVar(out, "o", ".", "")
	pos, err := c.parse(set, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return c.fail("cli.needFile")
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		return err
	}
	type item struct {
		name string
		tex  *wad.MipTex
	}
	var items []item
	switch {
	case hpak.IsHPAK(data):
		sprays, err := hpak.Sprays(data)
		if err != nil {
			return c.fail("err.viewerFile")
		}
		for _, s := range sprays {
			items = append(items, item{s.ID(), s.Tex})
		}
	case wad.IsWAD(data):
		texs, err := wad.ReadTextures(data)
		if err != nil {
			return err
		}
		base := strings.TrimSuffix(filepath.Base(pos[0]), filepath.Ext(pos[0]))
		for _, t := range texs {
			name := t.Name
			if len(texs) == 1 {
				name = base
			}
			items = append(items, item{name, t.Tex})
		}
	default:
		return c.fail("err.viewerFile")
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	used := map[string]bool{}
	for _, it := range items {
		base := safeName(it.name)
		name := base
		for i := 2; used[strings.ToLower(name)]; i++ {
			name = base + "-" + strconv.Itoa(i)
		}
		used[strings.ToLower(name)] = true
		if err := imageio.WritePNG(filepath.Join(*out, name+".png"), it.tex.Image(0)); err != nil {
			return err
		}
	}
	c.say("cli.extracted", len(items), *out)
	return nil
}

// safeName makes a texture name usable as a file name.
func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(s))
	if s == "" {
		return "image"
	}
	return s
}

// ---------------------------------------------------------------- lock & restore

// mods returns the mod folders named on the command line, or the ones
// install would use.
func (c *cli) mods(name string, args []string) ([]target, *targetFlags, error) {
	set := newFlags(name)
	tf := addTargetFlags(set)
	pos, err := c.parse(set, args)
	if err != nil {
		return nil, nil, err
	}
	if len(pos) == 0 {
		t, err := c.targets(tf)
		return t, tf, err
	}
	var out []target
	for _, p := range pos {
		p = filepath.Clean(p)
		if strings.EqualFold(filepath.Base(p), games.SprayFile) {
			p = filepath.Dir(p)
		}
		if !games.IsMod(p) {
			return nil, nil, c.fail("cli.needMod")
		}
		out = append(out, target{filepath.Base(p), p})
	}
	return out, tf, nil
}

func (c *cli) lock(args []string, readOnly bool) error {
	targets, _, err := c.mods("lock", args)
	if err != nil {
		return err
	}
	for _, t := range targets {
		p := filepath.Join(t.path, games.SprayFile)
		if _, err := os.Stat(p); err != nil {
			c.complain("cli.installFailed", t.name, c.t("games.noSpray"))
			continue
		}
		if err := games.SetReadOnly(p, readOnly); err != nil {
			return err
		}
		if readOnly {
			c.say("cli.locked", p)
		} else {
			c.say("cli.unlocked", p)
		}
	}
	return nil
}

func (c *cli) restore(args []string) error {
	targets, tf, err := c.mods("restore", args)
	if err != nil {
		return err
	}
	for _, t := range targets {
		err := games.RestoreBackup(t.path, !tf.noLock)
		if errors.Is(err, fs.ErrNotExist) {
			c.complain("cli.noBackup", t.path)
			continue
		}
		if err != nil {
			return err
		}
		c.say("cli.restored", filepath.Join(t.path, games.SprayFile))
	}
	return nil
}
