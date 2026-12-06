package ui

import "testing"

func TestNewsFeedFilters(t *testing.T) {
	m := testModel(t)
	want := []int{3, 2, 1, 1}
	for filter, expected := range want {
		m.newsFilter = filter
		if got := len(m.visibleNews()); got != expected {
			t.Errorf("filter %d (%s): got %d stories, want %d", filter, m.newsFilterLabel(), got, expected)
		}
	}
}

func TestUsableArticleURL(t *testing.T) {
	if usableArticleURL("https://www.cnbc.com/story.html") != true {
		t.Fatal("CNBC link should be usable")
	}
	if usableArticleURL("https://finnhub.io/api/news?id=123") {
		t.Fatal("Finnhub API links should not be opened as articles")
	}
	if usableArticleURL("javascript:alert(1)") {
		t.Fatal("non-http links must be rejected")
	}
}
