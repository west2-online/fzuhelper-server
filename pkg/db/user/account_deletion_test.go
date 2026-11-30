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
	"database/sql"
	"errors"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
)

type dryRunConnPool struct{}

func (dryRunConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) { return nil, nil }
func (dryRunConnPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, nil
}

func (dryRunConnPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, nil
}
func (dryRunConnPool) QueryRowContext(context.Context, string, ...any) *sql.Row { return nil }

func TestDBUser_AccountDeletionDryRunSQL(t *testing.T) {
	dryDB, err := gorm.Open(mysql.New(mysql.Config{
		SkipInitializeWithVersion: true,
		Conn:                      dryRunConnPool{},
	}), &gorm.Config{DryRun: true})
	require.NoError(t, err)

	type testCase struct {
		name           string
		buildStmt      func() *gorm.Statement
		expectContains []string
		expectVars     []any
	}

	testCases := []testCase{
		{
			name: "submit upsert sql",
			buildStmt: func() *gorm.Statement {
				return dryDB.Table(constants.AccountDeletionTableName).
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
						"stu_id":             "102300217",
						"first_submitted_at": gorm.Expr("UTC_TIMESTAMP(3)"),
						"last_submitted_at":  gorm.Expr("UTC_TIMESTAMP(3)"),
					}).Statement
			},
			expectContains: []string{
				"INSERT INTO `account_deletion_request`",
				"UTC_TIMESTAMP(3)",
				"ON DUPLICATE KEY UPDATE `last_submitted_at`=GREATEST(last_submitted_at, UTC_TIMESTAMP(3))",
			},
			expectVars: []any{"102300217"},
		},
		{
			name: "cancel on login sql",
			buildStmt: func() *gorm.Statement {
				return dryDB.Table(constants.AccountDeletionTableName).
					Where("stu_id = ? AND pending_flag = 1", "102300217").
					Where("last_submitted_at <= UTC_TIMESTAMP(3) AND cooldown_ends_at > UTC_TIMESTAMP(3)").
					Updates(map[string]any{
						"status":      model.DeletionCancelled,
						"resolved_at": gorm.Expr("UTC_TIMESTAMP(3)"),
					}).Statement
			},
			expectContains: []string{
				"UPDATE `account_deletion_request` SET",
				"`resolved_at`=UTC_TIMESTAMP(3)",
				"`status`=?",
				"stu_id = ? AND pending_flag = 1",
				"last_submitted_at <= UTC_TIMESTAMP(3) AND cooldown_ends_at > UTC_TIMESTAMP(3)",
			},
		},
		{
			name: "complete sql",
			buildStmt: func() *gorm.Statement {
				return dryDB.Table(constants.AccountDeletionTableName).
					Where("id = ? AND status = ? AND cooldown_ends_at <= UTC_TIMESTAMP(3)", int64(7), model.DeletionPending).
					Updates(map[string]any{
						"status":      model.DeletionCompleted,
						"resolved_at": gorm.Expr("UTC_TIMESTAMP(3)"),
					}).Statement
			},
			expectContains: []string{
				"UPDATE `account_deletion_request` SET",
				"`resolved_at`=UTC_TIMESTAMP(3)",
				"`status`=?",
				"id = ? AND status = ? AND cooldown_ends_at <= UTC_TIMESTAMP(3)",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			stmt := tc.buildStmt()
			sqlStr := stmt.SQL.String()
			for _, part := range tc.expectContains {
				assert.Contains(t, sqlStr, part)
			}
			if tc.expectVars != nil {
				assert.Equal(t, tc.expectVars, stmt.Vars)
			}
		})
	}
}

func TestDBUser_SubmitAccountDeletion(t *testing.T) {
	type testCase struct {
		name           string
		stuID          string
		mockTxErr      error
		expectingError bool
	}

	testCases := []testCase{
		{
			name:           "success",
			stuID:          "102300217",
			expectingError: false,
		},
		{
			name:           "db error",
			stuID:          "102300217",
			mockTxErr:      gorm.ErrInvalidDB,
			expectingError: true,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockGormDB := new(gorm.DB)
			dbUser := NewDBUser(mockGormDB, new(utils.Snowflake))

			mockey.Mock((*gorm.DB).WithContext).To(func(_ context.Context) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Transaction).To(func(fc func(tx *gorm.DB) error, _ ...*sql.TxOptions) error {
				if tc.mockTxErr != nil {
					return tc.mockTxErr
				}
				return fc(mockGormDB)
			}).Build()
			mockey.Mock((*gorm.DB).Table).To(func(_ string, _ ...any) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Clauses).To(func(_ ...clause.Expression) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Create).To(func(_ any) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Where).To(func(_ any, _ ...any) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Take).To(func(dest any, _ ...any) *gorm.DB {
				if rec, ok := dest.(*model.AccountDeletionRequest); ok {
					rec.ID = 7
					rec.StuID = tc.stuID
					rec.Status = model.DeletionPending
				}
				return mockGormDB
			}).Build()

			rec, err := dbUser.SubmitAccountDeletion(context.Background(), tc.stuID)
			if tc.expectingError {
				require.Error(t, err)
				assert.Nil(t, rec)
			} else {
				require.NoError(t, err)
				assert.Equal(t, int64(7), rec.ID)
				assert.Equal(t, tc.stuID, rec.StuID)
			}
		})
	}
}

func TestDBUser_CompleteAccountDeletion(t *testing.T) {
	type testCase struct {
		name           string
		id             int64
		rowsAffected   int64
		mockErr        error
		expectUpdated  bool
		expectingError bool
	}

	testCases := []testCase{
		{
			name:          "updated",
			id:            7,
			rowsAffected:  1,
			expectUpdated: true,
		},
		{
			name:          "not updated",
			id:            7,
			rowsAffected:  0,
			expectUpdated: false,
		},
		{
			name:           "db error",
			id:             7,
			mockErr:        errors.New("db down"),
			expectingError: true,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockGormDB := new(gorm.DB)
			dbUser := NewDBUser(mockGormDB, new(utils.Snowflake))

			mockey.Mock((*gorm.DB).WithContext).To(func(_ context.Context) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Table).To(func(_ string, _ ...any) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Where).To(func(_ any, _ ...any) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Updates).To(func(_ any) *gorm.DB {
				return &gorm.DB{RowsAffected: tc.rowsAffected, Error: tc.mockErr}
			}).Build()

			completed, err := dbUser.CompleteAccountDeletion(context.Background(), tc.id)
			if tc.expectingError {
				require.Error(t, err)
				assert.False(t, completed)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.expectUpdated, completed)
			}
		})
	}
}

func TestDBUser_GetAccountDeletionByID(t *testing.T) {
	type testCase struct {
		name           string
		id             int64
		mockStatus     string
		mockErr        error
		expectExist    bool
		expectingError bool
	}

	testCases := []testCase{
		{
			name:        "found",
			id:          7,
			mockStatus:  model.DeletionCancelled,
			expectExist: true,
		},
		{
			name:        "not found",
			id:          99,
			mockErr:     gorm.ErrRecordNotFound,
			expectExist: false,
		},
		{
			name:           "db error",
			id:             99,
			mockErr:        errors.New("db down"),
			expectingError: true,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockGormDB := new(gorm.DB)
			dbUser := NewDBUser(mockGormDB, new(utils.Snowflake))

			mockey.Mock((*gorm.DB).WithContext).To(func(_ context.Context) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Table).To(func(_ string, _ ...any) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Where).To(func(_ any, _ ...any) *gorm.DB { return mockGormDB }).Build()
			mockey.Mock((*gorm.DB).Take).To(func(dest any, _ ...any) *gorm.DB {
				if tc.mockErr != nil {
					return &gorm.DB{Error: tc.mockErr}
				}
				if rec, ok := dest.(*model.AccountDeletionRequest); ok {
					rec.ID = tc.id
					rec.Status = tc.mockStatus
				}
				return mockGormDB
			}).Build()

			exist, rec, err := dbUser.GetAccountDeletionByID(context.Background(), tc.id)
			if tc.expectingError {
				require.Error(t, err)
				assert.False(t, exist)
				assert.Nil(t, rec)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.expectExist, exist)
				if tc.expectExist {
					require.NotNil(t, rec)
					assert.Equal(t, tc.mockStatus, rec.Status)
				} else {
					assert.Nil(t, rec)
				}
			}
		})
	}
}
