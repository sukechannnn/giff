package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefinitionRegexp(t *testing.T) {
	tests := []struct {
		lang string
		line string
		want bool
	}{
		{"go", "func Foo() {", true},
		{"go", "func (r *Repo) Foo(x int) error {", true},
		{"go", "type Foo struct {", true},
		{"go", "const Foo = 1", true},
		{"python", "def Foo(self):", true},
		{"ruby", "  def self.Foo", true},
		{"ruby", "class Foo < Base", true},
		{"js", "export default async function Foo() {", true},
		{"js", "export const Foo = () => {}", true},
		{"js", "export interface Foo {", true},
		{"rust", "pub(crate) fn Foo() {", true},
		{"go", "	return Foo()", false},
		{"go", "// Foo does things", false},
		{"go", "func FooBar() {", false},
		{"go", "x := Foo", false},
		{"ruby", "  FOO_BAR = 1", false},
		{"ruby", "  attr_reader :foo, :Foo", true},
		{"ruby", "  attr_accessor(:Foo)", true},
		{"ruby", "  delegate :bar, to: :Foo", false},
		{"ruby", "  let!(:Foo) { create(:user) }", true},
		{"ruby", "  subject(:Foo) { described_class.new }", true},
		{"ruby", "  alias_method :Foo, :bar", true},
		{"ruby", "  alias_method :bar, :Foo", false},
		{"ruby", "  alias Foo bar", true},
		{"ruby", "  define_method(:Foo) do", true},
		{"ruby", "  scope :Foo, -> { where(x: 1) }", true},
		{"ruby", "  has_many :Foo, dependent: :destroy", true},
		{"ruby", "  belongs_to :Foo", true},
		{"ruby", "  create(:Foo)", false},
		// A constant, and nothing that only reads or compares it
		{"ruby", "  Foo = Struct.new(:a)", true},
		{"ruby", "Admin::Foo ||= 1", true},
		{"ruby", "  Foo == 1", false},
		{"ruby", "  Foo =~ /x/", false},
		{"ruby", "  { Foo => 1 }", false},
		// The patterns of one language never count in another
		{"ruby", "function Foo() {", false},
		{"go", "def Foo", false},
		{"python", "  def self.Foo", false},
		{"python", "  scope :Foo", false},
		{"js", "  attr_reader :Foo", false},
	}
	for _, tt := range tests {
		if got := newDefinitionMatcher(tt.lang, "Foo").MatchString(tt.line); got != tt.want {
			t.Errorf("%s %q: match = %v, want %v", tt.lang, tt.line, got, tt.want)
		}
	}
}

// A Ruby method name can end with ? or !
func TestDefinitionRegexpRubyMarks(t *testing.T) {
	tests := []struct {
		name, line string
		want       bool
	}{
		{"valid?", "  def valid?(x)", true},
		{"valid?", "  def self.valid?", true},
		{"valid?", "  def valid", false},
		{"valid?", "  def invalid?", false},
		{"save!", "  def save!", true},
		{"admin?", "  attr_reader :admin?", true},
		{"admin?", "  delegate :admin?, to: :user", true},
		{"valid", "  def valid?(x)", true},
		{"Validators", "module RecallExternalHostedMeeting::Validators", true},
		{"MeetingUrl", "class RecallExternalHostedMeeting::MeetingUrl < Data.define(:kind)", true},
		{"RecallExternalHostedMeeting", "module RecallExternalHostedMeeting::Validators", false},
	}
	for _, tt := range tests {
		if got := newDefinitionMatcher("ruby", tt.name).MatchString(tt.line); got != tt.want {
			t.Errorf("%s in %q: match = %v, want %v", tt.name, tt.line, got, tt.want)
		}
	}
}

// A lowercase name is never a constant, so assigning to it does not count
func TestDefinitionRegexpLocalVariable(t *testing.T) {
	if newDefinitionMatcher("ruby", "foo").MatchString("  foo = 1") {
		t.Error("an assignment to a local variable counts as its definition")
	}
	if !newDefinitionMatcher("ruby", "foo").MatchString("  attr_reader :foo") {
		t.Error("attr_reader of a lowercase name does not count")
	}
}

// Members of classes and objects, constants of a module, and what frameworks
// define, with a lowercase name as they mostly have
func TestDefinitionMembers(t *testing.T) {
	tests := []struct {
		lang string
		line string
		want bool
	}{
		// JavaScript / TypeScript methods
		{"js", "  foo() {", true},
		{"js", "  async foo(a, b) {", true},
		{"js", "  static *foo() {", true},
		{"js", "  get foo() {", true},
		{"js", "  private async foo(a: string): Promise<void> {", true},
		{"js", "  foo<T>(a: T): T {", true},
		{"js", "  #foo() {", true},
		{"js", "  public foo(", true},
		{"js", "  foo(", false},
		{"js", "  foo(a);", false},
		{"js", "  foo(function () {", false},
		{"js", "  foo(() => {", false},
		{"js", "  foo(a, (b) => {", false},
		{"js", "  if (foo) {", false},
		{"js", "    foo(id: $id) {", false},
		// JavaScript / TypeScript fields
		{"js", "  foo: string;", true},
		{"js", "  foo?: number;", true},
		{"js", "  readonly foo: Map<string, number>;", true},
		{"js", "  private foo = 1;", true},
		{"js", "  static foo", true},
		{"js", "  #foo = 1;", true},
		{"js", "  foo = () => {", true},
		{"js", "  foo = async (a: string) => {", true},
		{"js", "  foo = 1;", false},
		{"js", "  foo: 1,", false},
		{"js", "  return foo;", false},
		// Functions in an object
		{"js", "  foo: function (a) {", true},
		{"js", "  foo: async (a) => {", true},
		{"js", "  foo: a => a + 1,", true},
		{"js", "  foo: bar,", false},
		// Python globals, annotated fields and frameworks
		{"python", "foo = 1", true},
		{"python", "foo: int = 1", true},
		{"python", "foo == 1", false},
		{"python", "    foo = 1", false},
		{"python", "    foo: int", true},
		{"python", "    foo: Optional[str] = None", true},
		{"python", "    foo: Dict[str, int] = field(default_factory=dict)", true},
		{"python", "    foo: int,", false},
		{"python", "    foo: int = 0,", false},
		{"python", "    foo = models.CharField(max_length=10)", true},
		{"python", "    foo = models.ForeignKey(User, on_delete=models.CASCADE)", true},
		{"python", "    foo = serializers.SerializerMethodField()", true},
		{"python", "    foo = Column(Integer, primary_key=True)", true},
		{"python", "    foo: Mapped[int] = mapped_column()", true},
		{"python", "    foo = db.relationship('Bar')", true},
		{"python", "    foo = bar(1)", false},
		{"python", "    foo = models.split_texts(texts)", false},
		{"python", "        foo=models.CharField(),", false},
		{"python", "    else: foo", false},
		// FactoryBot
		{"ruby", "  factory :foo do", true},
		{"ruby", "  factory :foo, class: 'User' do", true},
		{"ruby", "    trait :foo do", true},
		{"ruby", "    sequence(:foo) { |n| n }", true},
		{"ruby", "    create(:foo)", false},
		// Members of one language never count in another
		{"ruby", "  foo() {", false},
		{"python", "  private foo = 1;", false},
		{"js", "    foo = models.CharField()", false},
	}
	for _, tt := range tests {
		if got := newDefinitionMatcher(tt.lang, "foo").MatchString(tt.line); got != tt.want {
			t.Errorf("%s %q: match = %v, want %v", tt.lang, tt.line, got, tt.want)
		}
	}
}

// The lines of a language not known never count
func TestDefinitionRegexpUnknownLanguage(t *testing.T) {
	for _, lang := range []string{".java", ""} {
		if def := newDefinitionMatcher(lang, "Foo"); def != nil {
			t.Errorf("%q: regexp = %v, want none", lang, def)
		}
	}
}

func TestLanguageOf(t *testing.T) {
	tests := map[string]string{
		"app/a.rb":     "ruby",
		"lib/Rakefile": "ruby",
		"web/c.TSX":    "js",
		"x.mjs":        "js",
		"main.go":      "go",
		"Foo.java":     ".java",
		"Makefile":     "",
	}
	for path, want := range tests {
		if got := LanguageOf(path); got != want {
			t.Errorf("LanguageOf(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestFindDefinitions(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, content string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write("a.go", "package a\n\nfunc Foo() {}\n\nfunc bar() { Foo() }\n")
	write("sub/b.go", "package sub\n\n// Foo is not here\ntype Foo int\n")
	write("sub/c.go", "package sub\n\nvar s = `\ndef Foo\n`\n")
	// No language giff knows of
	write("d.java", "class Foo {}\n")
	run("add", "a.go")
	// sub/b.go stays untracked

	got, err := FindDefinitions(dir, "Foo")
	if err != nil {
		t.Fatal(err)
	}
	want := []Location{
		{Path: "a.go", Line: 3, Text: "func Foo() {}"},
		{Path: "sub/b.go", Line: 4, Text: "type Foo int"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FindDefinitions = %+v, want %+v", got, want)
	}

	if got, err := FindDefinitions(dir, "missing"); err != nil || got != nil {
		t.Errorf("FindDefinitions(missing) = %+v, %v; want nothing", got, err)
	}
}

func TestFindUsesHasTheDefinitionAndItsCallers(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package a\n\nfunc greet() {}\n\nfunc main() {\n\tgreet()\n\tgreeting()\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	uses, err := FindUses(repo, "greet")
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, u := range uses {
		lines = append(lines, u.Line)
	}
	// greeting is another word
	if !reflect.DeepEqual(lines, []int{3, 6}) {
		t.Errorf("FindUses() lines = %v, want [3 6]", lines)
	}
}
