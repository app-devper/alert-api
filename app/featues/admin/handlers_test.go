package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"alert/app/core/constant"
	"alert/app/data/entities"
	"alert/app/data/repositories"
	"alert/app/domain"
	"alert/app/domain/staff"

	"github.com/app-devper/um-api/sessionclient"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
)

func TestUpsertPermissionRejectsAWhitespaceBranch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/admin/permissions",
		strings.NewReader(`{"userId":"u1","branchId":"   ","active":true}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	handleUpsertPermission(ctx, nil)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "AD-400-002") {
		t.Fatalf("expected AD-400-002, got %s", w.Body.String())
	}
}

type auditStub struct {
	repositories.IAuditLog
	recorded []entities.AuditLog
}

func (s *auditStub) Record(log entities.AuditLog) { s.recorded = append(s.recorded, log) }

type permissionStub struct {
	repositories.IStaffPermission
	upserted []entities.StaffPermission
}

func (s *permissionStub) UpsertPermission(permission entities.StaffPermission) error {
	s.upserted = append(s.upserted, permission)
	return nil
}

func adminContext(w *httptest.ResponseRecorder, body string) *gin.Context {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/admin/permissions", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set("ClientId", "c01")
	ctx.Set("UserId", "admin1")
	ctx.Set("Role", string(sessionclient.RoleAdmin))
	return ctx
}

func TestUpsertPermissionAuditFallsBackToTheSessionWithoutStaff(t *testing.T) {
	audit, permissions := &auditStub{}, &permissionStub{}
	repo := &domain.Repository{AuditLog: audit, StaffPermission: permissions}
	w := httptest.NewRecorder()
	ctx := adminContext(w, `{"userId":"u2","branchId":"B3","active":true}`)

	handleUpsertPermission(ctx, repo)

	if w.Code != http.StatusOK || len(permissions.upserted) != 1 {
		t.Fatalf("expected 200 and one upsert, got %d %s", w.Code, w.Body.String())
	}
	if len(audit.recorded) != 1 {
		t.Fatalf("expected one Audit entry, got %+v", audit.recorded)
	}
	entry := audit.recorded[0]
	if entry.ClientId != "c01" || entry.Actor != "admin1" || entry.BranchId != "" || entry.Action != constant.ActionUpdatePermission {
		t.Fatalf("Audit entry not taken from the session keys: %+v", entry)
	}
}

func TestAuditAdminUsesTheStaffsClientBranchAndActor(t *testing.T) {
	audit := &auditStub{}
	repo := &domain.Repository{AuditLog: audit}
	ctx := adminContext(httptest.NewRecorder(), "")
	ctx.Set("ClientId", "session-client")
	ctx.Set("UserId", "session-user")
	staff.Set(ctx, staff.FromPermission("staff1", sessionclient.RoleAdmin, entities.StaffPermission{ClientId: "c01", BranchId: "B7"}))

	auditAdmin(ctx, repo, constant.ActionUpdateSetting, bson.M{"retentionHours": 6})

	if len(audit.recorded) != 1 {
		t.Fatalf("expected one Audit entry, got %+v", audit.recorded)
	}
	entry := audit.recorded[0]
	if entry.ClientId != "c01" || entry.BranchId != "B7" || entry.Actor != "staff1" || entry.Action != constant.ActionUpdateSetting {
		t.Fatalf("Audit entry not taken from the Staff: %+v", entry)
	}
}

type qrStub struct {
	repositories.IQrToken
	created []entities.QrToken
}

func (s *qrStub) CreateQrToken(qr entities.QrToken) (entities.QrToken, error) {
	s.created = append(s.created, qr)
	return qr, nil
}

func TestCreateQrStoresTheTrimmedBranch(t *testing.T) {
	qrs := &qrStub{}
	repo := &domain.Repository{QrToken: qrs, AuditLog: &auditStub{}}
	w := httptest.NewRecorder()

	handleCreateQr(adminContext(w, `{"branchId":" B1 ","tableNo":"3"}`), repo)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if len(qrs.created) != 1 || qrs.created[0].BranchId != "B1" {
		t.Fatalf("expected one QR at Branch %q, got %+v", "B1", qrs.created)
	}
}

func TestCreateQrRejectsAWhitespaceBranch(t *testing.T) {
	qrs := &qrStub{}
	w := httptest.NewRecorder()

	handleCreateQr(adminContext(w, `{"branchId":"   "}`), &domain.Repository{QrToken: qrs, AuditLog: &auditStub{}})

	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "AD-400-002") {
		t.Fatalf("expected 400 AD-400-002, got %d: %s", w.Code, w.Body.String())
	}
	if len(qrs.created) != 0 {
		t.Fatalf("no QR may be created for a blank Branch, got %+v", qrs.created)
	}
}

type qrListStub struct {
	repositories.IQrToken
	filters []string
}

func (s *qrListStub) GetQrTokens(_ string, branchId string) ([]entities.QrToken, error) {
	s.filters = append(s.filters, branchId)
	return nil, nil
}

func TestListQrFiltersByTheTrimmedBranch(t *testing.T) {
	cases := map[string]string{"%20B1%20": "B1", "%20%20": "", "": ""}
	for query, want := range cases {
		qrs := &qrListStub{}
		w := httptest.NewRecorder()
		ctx := adminContext(w, "")
		ctx.Request = httptest.NewRequest(http.MethodGet, "/admin/qr?branchId="+query, nil)

		handleListQr(ctx, &domain.Repository{QrToken: qrs})

		if w.Code != http.StatusOK || len(qrs.filters) != 1 || qrs.filters[0] != want {
			t.Errorf("branchId=%q: expected 200 filtering by %q, got %d %q", query, want, w.Code, qrs.filters)
		}
	}
}
