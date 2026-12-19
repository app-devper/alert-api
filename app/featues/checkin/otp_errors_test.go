package checkin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"alert/app/data/entities"
	"alert/app/data/repositories"
	"alert/app/domain"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type checkInRefStub struct {
	repositories.ICheckIn
	err   error
	asked int
}

func (s *checkInRefStub) FindCheckInByRef(clientId string, id primitive.ObjectID) (entities.CheckIn, error) {
	s.asked++
	return entities.CheckIn{Id: id, ClientId: clientId}, s.err
}

type otpLookupStub struct {
	repositories.IOtpRequest
	err error
}

func (s otpLookupStub) GetLatestByCheckInId(string, primitive.ObjectID) (entities.OtpRequest, error) {
	return entities.OtpRequest{}, s.err
}

type failingSettings struct{ repositories.IBranchSetting }

func (failingSettings) GetSetting(string, string) (entities.BranchSetting, error) {
	return entities.BranchSetting{}, errors.New("server selection error: mongo-internal-7:27017")
}

func callWithRef(handler func(*gin.Context, *domain.Repository), ref string, body string, repository *domain.Repository) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/public/check-ins/"+ref+"/verify", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = gin.Params{{Key: "id", Value: ref}}
	handler(ctx, repository)
	return w
}

func TestOtpLookupsReportWhyTheyFailed(t *testing.T) {
	ref := "c01." + primitive.NewObjectID().Hex()
	body := `{"otp":"123456"}`
	cases := []struct {
		name    string
		handler func(*gin.Context, *domain.Repository)
		checkIn error
		otp     error
		want    int
	}{
		{"verify: check-in lookup down", handleVerifyOtp, errMongoDown, nil, http.StatusInternalServerError},
		{"verify: unknown check-in", handleVerifyOtp, mongo.ErrNoDocuments, nil, http.StatusNotFound},
		{"verify: OTP lookup down", handleVerifyOtp, nil, errMongoDown, http.StatusInternalServerError},
		{"verify: no OTP sent", handleVerifyOtp, nil, mongo.ErrNoDocuments, http.StatusGone},
		{"resend: check-in lookup down", handleResendOtp, errMongoDown, nil, http.StatusInternalServerError},
		{"resend: unknown check-in", handleResendOtp, mongo.ErrNoDocuments, nil, http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repository := &domain.Repository{CheckIn: &checkInRefStub{err: c.checkIn}, OtpRequest: otpLookupStub{err: c.otp}}

			w := callWithRef(c.handler, ref, body, repository)

			if w.Code != c.want {
				t.Fatalf("expected %d, got %d: %s", c.want, w.Code, w.Body.String())
			}
		})
	}
}

func TestACheckInRefWithAMalformedClientIsRefusedBeforeAnyLookup(t *testing.T) {
	checkIns := &checkInRefStub{}

	w := callWithRef(handleResendOtp, "ab/c."+primitive.NewObjectID().Hex(), "", &domain.Repository{CheckIn: checkIns})

	if w.Code != http.StatusBadRequest || checkIns.asked != 0 {
		t.Fatalf("expected 400 with no lookup, got %d after %d lookups", w.Code, checkIns.asked)
	}
}

func TestAFailedPublicRequestDoesNotShowTheDatabaseError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/public/branch?clientId=c01&branchId=B1", nil)

	handleResolveBranch(ctx, &domain.Repository{BranchSetting: failingSettings{}})

	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "mongo-internal") {
		t.Fatalf("expected 500 without the database error, got %d: %s", w.Code, w.Body.String())
	}
}
