// Package inference exposes the approved local chat model to authorized project callers.
package inference

import (
	"context"
	"errors"
	"strconv"
	"time"

	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var ErrBudget = errors.New("project output token budget exhausted")

// Budget reserves the maximum completion size before sending an inference
// request. All gateway replicas share the resource-version check.
type Budget struct {
	Client                    client.Client
	Namespace, Project, Model string
}

func (b Budget) Reserve(ctx context.Context, tokens int64) error {
	if tokens <= 0 {
		return errors.New("positive token reservation required")
	}
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var m core.ConfigMap
		if err := b.Client.Get(ctx, types.NamespacedName{Namespace: b.Namespace, Name: "paradise-model-budget"}, &m); err != nil {
			return err
		}
		if m.Data["project"] != b.Project || m.Data["model"] != b.Model {
			return errors.New("budget binding differs from gateway")
		}
		limit, err := strconv.ParseInt(m.Data["dailyOutputTokens"], 10, 64)
		if err != nil || limit < 0 {
			return errors.New("invalid budget limit")
		}
		used, err := strconv.ParseInt(m.Data["reserved"], 10, 64)
		if err != nil || used < 0 {
			return errors.New("invalid budget balance")
		}
		day, err := time.Parse(time.DateOnly, m.Data["day"])
		if err != nil {
			return errors.New("invalid budget day")
		}
		today := time.Now().UTC().Truncate(24 * time.Hour)
		if day.After(today) {
			return errors.New("budget day is in the future")
		}
		if day.Before(today) {
			used = 0
		}
		if used > limit || tokens > limit-used {
			return ErrBudget
		}
		m.Data["reserved"] = strconv.FormatInt(used+tokens, 10)
		m.Data["day"] = today.Format(time.DateOnly)
		return b.Client.Update(ctx, &m)
	})
}
