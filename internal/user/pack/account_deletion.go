/*
Copyright 2024 The west2-online Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package pack

import (
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	dbmodel "github.com/west2-online/fzuhelper-server/pkg/db/model"
)

func BuildAccountDeletionRecord(r *dbmodel.AccountDeletionRequest) *model.AccountDeletionRecord {
	if r == nil {
		return nil
	}
	record := &model.AccountDeletionRecord{
		Id:               r.ID,
		StuId:            r.StuID,
		Status:           r.Status,
		FirstSubmittedAt: r.FirstSubmittedAt.UnixMilli(),
		LastSubmittedAt:  r.LastSubmittedAt.UnixMilli(),
		CooldownEndsAt:   r.CooldownEndsAt.UnixMilli(),
	}
	if r.ResolvedAt != nil {
		resolvedAt := r.ResolvedAt.UnixMilli()
		record.ResolvedAt = &resolvedAt
	}
	return record
}

func BuildAccountDeletionRecords(records []dbmodel.AccountDeletionRequest) []*model.AccountDeletionRecord {
	res := make([]*model.AccountDeletionRecord, 0, len(records))
	for i := range records {
		res = append(res, BuildAccountDeletionRecord(&records[i]))
	}
	return res
}
