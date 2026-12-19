package checkin

import (
	"net/http"

	"alert/app/core/errcode"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

const internalErrorMessage = "something went wrong, please try again"

// abortInternal answers 500 with a fixed message: these routes are public, so
// the cause is logged here and never sent to the caller.
func abortInternal(ctx *gin.Context, code string, err error) {
	logrus.WithError(err).WithFields(logrus.Fields{
		"route": ctx.FullPath(),
		"code":  code,
	}).Error("check-in request failed")
	errcode.Abort(ctx, http.StatusInternalServerError, code, internalErrorMessage)
}
