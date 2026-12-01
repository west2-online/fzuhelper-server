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

package user

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/logger"
)

func (c *DBUser) SubmitAccountDeletion(ctx context.Context, stuID string) (*model.AccountDeletionRequest, error) {
	var record model.AccountDeletionRequest
	err := c.client.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The unique pending row stays locked until its receipt has been read.
		err := tx.Table(constants.AccountDeletionTableName).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{
					{Name: "stu_id"},
					{Name: "pending_flag"},
				},
				DoUpdates: clause.Assignments(map[string]any{
					"last_submitted_at": gorm.Expr("GREATEST(last_submitted_at, UTC_TIMESTAMP(3))"),
				}),
			}).
			Create(map[string]any{
				"stu_id":             stuID,
				"first_submitted_at": gorm.Expr("UTC_TIMESTAMP(3)"),
				"last_submitted_at":  gorm.Expr("UTC_TIMESTAMP(3)"),
			}).Error
		if err != nil {
			return err
		}
		return tx.Table(constants.AccountDeletionTableName).
			Where("stu_id = ? AND pending_flag = 1", stuID).
			Take(&record).Error
	})
	if err != nil {
		logger.Errorf("dal.SubmitAccountDeletion error: %v", err)
		return nil, errno.Errorf(errno.InternalDatabaseErrorCode, "dal.SubmitAccountDeletion error: %v", err)
	}
	return &record, nil
}

func (c *DBUser) CancelAccountDeletionOnLogin(ctx context.Context, stuID string) error {
	err := c.client.WithContext(ctx).Table(constants.AccountDeletionTableName).
		Where("stu_id = ? AND pending_flag = 1", stuID).
		Where("last_submitted_at <= UTC_TIMESTAMP(3) AND cooldown_ends_at > UTC_TIMESTAMP(3)").
		Updates(map[string]any{
			"status":      model.DeletionCancelled,
			"resolved_at": gorm.Expr("UTC_TIMESTAMP(3)"),
		}).Error
	if err != nil {
		logger.Errorf("dal.CancelAccountDeletionOnLogin error: %v", err)
		return errno.Errorf(errno.InternalDatabaseErrorCode, "dal.CancelAccountDeletionOnLogin error: %v", err)
	}
	return nil
}

func (c *DBUser) CompleteAccountDeletion(ctx context.Context, id int64) (bool, error) {
	result := c.client.WithContext(ctx).Table(constants.AccountDeletionTableName).
		Where("id = ? AND status = ? AND cooldown_ends_at <= UTC_TIMESTAMP(3)", id, model.DeletionPending).
		Updates(map[string]any{
			"status":      model.DeletionCompleted,
			"resolved_at": gorm.Expr("UTC_TIMESTAMP(3)"),
		})
	if result.Error != nil {
		logger.Errorf("dal.CompleteAccountDeletion error: %v", result.Error)
		return false, errno.Errorf(errno.InternalDatabaseErrorCode, "dal.CompleteAccountDeletion error: %v", result.Error)
	}
	return result.RowsAffected > 0, nil
}

func (c *DBUser) GetAccountDeletionByID(ctx context.Context, id int64) (bool, *model.AccountDeletionRequest, error) {
	var record model.AccountDeletionRequest
	err := c.client.WithContext(ctx).Table(constants.AccountDeletionTableName).
		Where("id = ?", id).
		Take(&record).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil, nil
		}
		logger.Errorf("dal.GetAccountDeletionByID error: %v", err)
		return false, nil, errno.Errorf(errno.InternalDatabaseErrorCode, "dal.GetAccountDeletionByID error: %v", err)
	}
	return true, &record, nil
}

func (c *DBUser) ListAccountDeletionRequests(ctx context.Context, status string, offset, limit int) ([]model.AccountDeletionRequest, int64, error) {
	var records []model.AccountDeletionRequest
	var total int64
	err := c.client.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := tx.Table(constants.AccountDeletionTableName)
		if status != "" {
			query = query.Where("status = ?", status)
		}
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		if total == 0 {
			return nil
		}
		return query.Order("last_submitted_at DESC, id DESC").Limit(limit).Offset(offset).Find(&records).Error
	})
	if err != nil {
		logger.Errorf("dal.ListAccountDeletionRequests error: %v", err)
		return nil, 0, errno.Errorf(errno.InternalDatabaseErrorCode, "dal.ListAccountDeletionRequests error: %v", err)
	}
	return records, total, nil
}
