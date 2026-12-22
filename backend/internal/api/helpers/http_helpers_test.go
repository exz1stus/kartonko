package helpers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetCursorLimit(t *testing.T) {
	tests := []struct {
		query         string
		cursor, limit int
		wantErr       bool
	}{
		{query: "", cursor: 0, limit: 50},
		{query: "cursor=7&limit=30", cursor: 7, limit: 30},
		{query: "limit=100", limit: 100},
		{query: "limit=1000000", limit: MaxPageLimit},
		{query: "limit=0", wantErr: true},
		{query: "limit=-1", wantErr: true},
		{query: "cursor=-1", wantErr: true},
		{query: "limit=abc", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/?"+tt.query, nil)
			cursor, limit, err := GetCursorLimit(c)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.cursor, cursor)
			require.Equal(t, tt.limit, limit)
		})
	}
}
