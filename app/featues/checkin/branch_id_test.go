package checkin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"alert/app/data/entities"
	"alert/app/data/repositories"
	"alert/app/domain"
	"alert/app/domain/request"

	"github.com/gin-gonic/gin"
)

func TestDirectCheckInLinkUsesTheTrimmedBranch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, branchId, _, ok := resolveCheckInTarget(ctx, &domain.Repository{}, request.CreateCheckIn{ClientId: "c01", BranchId: " B1 "})

	if !ok || branchId != "B1" {
		t.Fatalf("expected Branch %q, got %q (ok=%v)", "B1", branchId, ok)
	}
}

func TestDirectCheckInLinkRejectsAWhitespaceBranch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)

	_, _, _, ok := resolveCheckInTarget(ctx, &domain.Repository{}, request.CreateCheckIn{ClientId: "c01", BranchId: "   "})

	if ok || w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "CK-400-001") {
		t.Fatalf("expected 400 CK-400-001, got ok=%v %d: %s", ok, w.Code, w.Body.String())
	}
}

type settingStub struct {
	repositories.IBranchSetting
	asked []string
}

func (s *settingStub) GetSetting(_ string, branchId string) (entities.BranchSetting, error) {
	s.asked = append(s.asked, branchId)
	return entities.BranchSetting{BranchId: branchId}, nil
}

func TestResolveBranchLooksUpTheTrimmedBranch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/checkin/branch?clientId=c01&branchId=%20B1%20", nil)
	settings := &settingStub{}

	handleResolveBranch(ctx, &domain.Repository{BranchSetting: settings})

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if len(settings.asked) != 1 || settings.asked[0] != "B1" {
		t.Fatalf("expected the setting of Branch %q, asked for %q", "B1", settings.asked)
	}
}

type legacyQrStub struct {
	repositories.IQrToken
}

func (legacyQrStub) GetActiveByToken(clientId string, token string) (entities.QrToken, error) {
	return entities.QrToken{ClientId: clientId, BranchId: "B1 ", Token: token, Active: true}, nil
}

// QRs printed before Branch ids were trimmed still carry the padded id; a new
// Check-in through one must land on the Branch its Staff can see.
func TestCheckInThroughALegacyQrUsesTheTrimmedBranch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, branchId, _, ok := resolveCheckInTarget(ctx, &domain.Repository{QrToken: legacyQrStub{}}, request.CreateCheckIn{QrToken: "c01.abc"})

	if !ok || branchId != "B1" {
		t.Fatalf("expected Branch %q, got %q (ok=%v)", "B1", branchId, ok)
	}
}

func TestResolveLegacyQrLooksUpTheTrimmedBranch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/checkin/qr/c01.abc", nil)
	ctx.Params = gin.Params{{Key: "token", Value: "c01.abc"}}
	settings := &settingStub{}

	handleResolveQr(ctx, &domain.Repository{QrToken: legacyQrStub{}, BranchSetting: settings})

	if w.Code != http.StatusOK || len(settings.asked) != 1 || settings.asked[0] != "B1" {
		t.Fatalf("expected 200 and the setting of Branch %q, got %d, asked for %q", "B1", w.Code, settings.asked)
	}
}
