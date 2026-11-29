package main

import "testing"

func TestDevelopmentPrivatePlaytestRequiresExplicitCompleteStudioPair(t *testing.T) {
	values := studioConfigValues()
	values["DREAMECHO_PRIVATE_PLAYTEST"] = "1"
	get := func(k string) string { return values[k] }
	if _, e := loadConfiguration(get); e == nil {
		t.Fatal("private playtest enabled without separate AUTHOR host")
	}
	values["DREAMECHO_STUDIO_HTTP_ADDRESS"] = "127.0.0.1:8081"
	values["DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON"] = "{}"
	c, e := loadConfiguration(get)
	if e != nil || !c.privatePlaytest {
		t.Fatal("explicit complete development pair refused", e)
	}
	values["DREAMECHO_PRIVATE_PLAYTEST"] = "true"
	if _, e = loadConfiguration(get); e == nil {
		t.Fatal("ambiguous private playtest flag accepted")
	}
	delete(values, "DREAMECHO_PRIVATE_PLAYTEST")
	c, e = loadConfiguration(get)
	if e != nil || c.privatePlaytest {
		t.Fatal("private playtest enabled by an ordinary Studio host", e)
	}
}
