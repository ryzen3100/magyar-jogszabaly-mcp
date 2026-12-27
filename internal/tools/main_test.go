package tools

import (
	"os"
	"testing"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store/storetest"
)

func TestMain(m *testing.M) {
	code := m.Run()
	storetest.PrintSkipNotice()
	os.Exit(code)
}
