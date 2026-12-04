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
	api "github.com/west2-online/fzuhelper-server/api/model/model"
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/base"
)

func BuildAccountDeletionRecord(record *model.AccountDeletionRecord) *api.AccountDeletionRecord {
	if record == nil {
		return nil
	}
	return &api.AccountDeletionRecord{
		ID:               record.Id,
		StuID:            record.StuId,
		Status:           record.Status,
		FirstSubmittedAt: record.FirstSubmittedAt,
		LastSubmittedAt:  record.LastSubmittedAt,
		CooldownEndsAt:   record.CooldownEndsAt,
		ResolvedAt:       record.ResolvedAt,
	}
}

func BuildAccountDeletionRecords(records []*model.AccountDeletionRecord) []*api.AccountDeletionRecord {
	if len(records) == 0 {
		return []*api.AccountDeletionRecord{}
	}
	return base.BuildTypeList(records, BuildAccountDeletionRecord)
}
