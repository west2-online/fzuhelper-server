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

package academic

import (
	"context"

	"github.com/west2-online/fzuhelper-server/internal/academic/pack"
	"github.com/west2-online/fzuhelper-server/internal/academic/service"
	"github.com/west2-online/fzuhelper-server/kitex_gen/academic"
	"github.com/west2-online/fzuhelper-server/pkg/base"
	metainfoContext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/singleflight"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
	"github.com/west2-online/jwch"
	"github.com/west2-online/yjsy"
)

// AcademicServiceImpl implements the last service interface defined in the IDL.
type AcademicServiceImpl struct {
	ClientSet *base.ClientSet
	taskQueue taskqueue.TaskQueue
}

func NewAcademicService(clientSet *base.ClientSet, taskQueue taskqueue.TaskQueue) *AcademicServiceImpl {
	return &AcademicServiceImpl{
		ClientSet: clientSet,
		taskQueue: taskQueue,
	}
}

// GetScores implements the AcademicServiceImpl interface.
func (s *AcademicServiceImpl) GetScores(ctx context.Context, _ *academic.GetScoresRequest) (resp *academic.GetScoresResponse, err error) {
	resp = new(academic.GetScoresResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(errno.ErrNoWithPreMessage(err, "Academic.GetScores: Get login data failed"))
		return resp, nil
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	isGraduate := utils.IsGraduate(loginData.Id)
	key := singleflight.Key(constants.SingleflightScoresPrefix, stuId, isGraduate)
	if isGraduate {
		scores, err := singleflight.Do(key, func() ([]*yjsy.Mark, error) {
			return service.NewAcademicService(ctx, s.ClientSet, s.taskQueue).GetScoresYjsy(loginData)
		})
		resp.Base = base.BuildBaseResp(err)
		if err != nil {
			return resp, nil
		}
		resp.Scores = pack.BuildScoresYjsy(scores)
		return resp, nil
	} else {
		scores, err := singleflight.Do(key, func() ([]*jwch.Mark, error) {
			return service.NewAcademicService(ctx, s.ClientSet, s.taskQueue).GetScores(loginData)
		})
		resp.Base = base.BuildBaseResp(err)
		if err != nil {
			return resp, nil
		}
		resp.Scores = pack.BuildScores(scores)
		return resp, nil
	}
}

// GetGPA implements the AcademicServiceImpl interface.
func (s *AcademicServiceImpl) GetGPA(ctx context.Context, _ *academic.GetGPARequest) (resp *academic.GetGPAResponse, err error) {
	resp = new(academic.GetGPAResponse)
	gpa, err := service.NewAcademicService(ctx, s.ClientSet, nil).GetGPA()
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Gpa = pack.BuildGPA(gpa)
	return resp, nil
}

// GetCredit implements the AcademicServiceImpl interface.
func (s *AcademicServiceImpl) GetCredit(ctx context.Context, _ *academic.GetCreditRequest) (resp *academic.GetCreditResponse, err error) {
	resp = new(academic.GetCreditResponse)
	credit, err := service.NewAcademicService(ctx, s.ClientSet, nil).GetCredit()
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Major = pack.BuildCredit(credit)
	// V2 接口可以辨别本专业和辅修专业
	return resp, nil
}

// GetUnifiedExam implements the AcademicServiceImpl interface.
func (s *AcademicServiceImpl) GetUnifiedExam(ctx context.Context, _ *academic.GetUnifiedExamRequest) (resp *academic.GetUnifiedExamResponse, err error) {
	resp = new(academic.GetUnifiedExamResponse)
	unifiedExam, err := service.NewAcademicService(ctx, s.ClientSet, nil).GetUnifiedExam()
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.UnifiedExam = pack.BuildUnifiedExam(unifiedExam)
	return resp, nil
}

// GetPlan implements the AcademicServiceImpl interface.
func (s *AcademicServiceImpl) GetPlan(ctx context.Context, _ *academic.GetPlanRequest) (resp *academic.GetPlanResponse, err error) {
	resp = new(academic.GetPlanResponse)
	url, err := service.NewAcademicService(ctx, s.ClientSet, nil).GetPlan()
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Url = url
	return resp, nil
}

// GetCreditV2 implements the AcademicServiceImpl interface.
func (s *AcademicServiceImpl) GetCreditV2(ctx context.Context, _ *academic.GetCreditV2Request) (resp *academic.GetCreditV2Response, err error) {
	resp = new(academic.GetCreditV2Response)
	credit, err := service.NewAcademicService(ctx, s.ClientSet, nil).GetCreditV2()
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Credit = pack.BuildCreditResponse(credit)
	return resp, nil
}
