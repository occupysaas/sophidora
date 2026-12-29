package storageformat

import "testing"

func TestWords(t *testing.T) {
	t.Parallel()
	for source, want := range map[string]string{
		"<h1>One</h1><p>two <strong>th</strong>ree<br/>four</p><ul><li>five</li></ul>":                                                                                                                                      "One\ntwo three\nfour\nfive",
		"<table><tbody><tr><td>a</td><td>b</td></tr></tbody></table>":                                                                                                                                                       "a\nb",
		`<ac:structured-macro ac:name="code"><ac:plain-text-body><![CDATA[x < y]]></ac:plain-text-body></ac:structured-macro>`:                                                                                              "x < y",
		`<ac:structured-macro ac:name="acme"><ac:rich-text-body><p>inside</p></ac:rich-text-body></ac:structured-macro>`:                                                                                                    "inside",
		`<p><ac:image ac:alt="A pad"><ri:attachment ri:filename="x.png" /></ac:image></p>`:                                                                                                                                  "A pad",
		`<ac:structured-macro ac:name="info"><ac:parameter ac:name="title">Mind</ac:parameter><ac:parameter ac:name="icon">false</ac:parameter><ac:rich-text-body><p>the gap</p></ac:rich-text-body></ac:structured-macro>`: "Mind\nthe gap",
		`<p>It is <ac:structured-macro ac:name="status"><ac:parameter ac:name="title">Ready</ac:parameter></ac:structured-macro> now</p>`:                                                                                   "It is Ready now",
		"": "",
	} {
		if got := Words(ToDoc(source)); got != want {
			t.Errorf("Words(%s) = %q, want %q", source, got, want)
		}
	}
	if got := Words(Whole("<p><b>broken &amp; kept")); got != "broken & kept" {
		t.Errorf("a page that can't be read = %q", got)
	}
}
