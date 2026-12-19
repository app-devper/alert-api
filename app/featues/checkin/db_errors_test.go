package checkin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"alert/app/data/entities"
	"alert/app/data/repositories"
	"alert/app/domain"
	"alert/app/domain/request"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"
)

var errMongoDown = errors.New("server selection timeout")

type qrLookupStub struct {
	repositories.IQrToken
	err   error
	asked int
}

func (s *qrLookupStub) GetActiveByToken(string, string) (entities.QrToken, error) {
	s.asked++
	return entities.QrToken{}, s.err
}

type sessionLookupStub struct {
	repositories.ICheckIn
	err   error
	asked int
}

func (s *sessionLookupStub) GetCheckInBySessionTokenHash(string, string) (entities.CheckIn, error) {
	s.asked++
	return entities.CheckIn{}, s.err
}

func resolveQr(token string, qr *qrLookupStub) int {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/public/qr/"+token, nil)
	ctx.Params = gin.Params{{Key: "token", Value: token}}
	handleResolveQr(ctx, &domain.Repository{QrToken: qr, BranchSetting: &settingStub{}})
	return w.Code
}

func checkInByQr(token string, qr *qrLookupStub) int {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	resolveCheckInTarget(ctx, &domain.Repository{QrToken: qr}, request.CreateCheckIn{QrToken: token})
	return w.Code
}

func withSession(token string, checkIns *sessionLookupStub) int {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	_, router := gin.CreateTestContext(w)
	router.GET("/me", requireCustomerSession(&domain.Repository{CheckIn: checkIns}), func(ctx *gin.Context) {
		ctx.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("X-Session-Token", token)
	router.ServeHTTP(w, req)
	return w.Code
}

func TestAQrLookupReportsWhyItFailed(t *testing.T) {
	cases := []struct {
		name  string
		token string
		err   error
		want  int
		asked int
	}{
		{"database down", "c01.abc", errMongoDown, http.StatusInternalServerError, 1},
		{"revoked or unknown", "c01.abc", mongo.ErrNoDocuments, http.StatusGone, 1},
		{"malformed client", "ab/c.abc", nil, http.StatusGone, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resolveStub, checkInStub := &qrLookupStub{err: c.err}, &qrLookupStub{err: c.err}

			resolved, checkedIn := resolveQr(c.token, resolveStub), checkInByQr(c.token, checkInStub)

			if resolved != c.want || checkedIn != c.want {
				t.Fatalf("expected %d from both, got resolve %d and check-in %d", c.want, resolved, checkedIn)
			}
			if resolveStub.asked != c.asked || checkInStub.asked != c.asked {
				t.Fatalf("expected %d lookups each, got %d and %d", c.asked, resolveStub.asked, checkInStub.asked)
			}
		})
	}
}

func TestASessionCheckReportsWhyItFailed(t *testing.T) {
	cases := []struct {
		name  string
		token string
		err   error
		want  int
		asked int
	}{
		{"database down", "c01.abc", errMongoDown, http.StatusInternalServerError, 1},
		{"unknown session", "c01.abc", mongo.ErrNoDocuments, http.StatusUnauthorized, 1},
		{"malformed client", "ab/c.abc", nil, http.StatusUnauthorized, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkIns := &sessionLookupStub{err: c.err}

			got := withSession(c.token, checkIns)

			if got != c.want || checkIns.asked != c.asked {
				t.Fatalf("expected %d after %d lookups, got %d after %d", c.want, c.asked, got, checkIns.asked)
			}
		})
	}
}
