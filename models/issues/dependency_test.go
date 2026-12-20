// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package issues_test

import (
	"testing"

	"gitea.dev/models/db"
	issues_model "gitea.dev/models/issues"
	"gitea.dev/models/unittest"
	user_model "gitea.dev/models/user"

	"github.com/stretchr/testify/assert"
)

func TestCreateIssueDependency(t *testing.T) {
	// Prepare
	assert.NoError(t, unittest.PrepareTestDatabase())

	user1, err := user_model.GetUserByID(t.Context(), 1)
	assert.NoError(t, err)

	issue1, err := issues_model.GetIssueByID(t.Context(), 1)
	assert.NoError(t, err)

	issue2, err := issues_model.GetIssueByID(t.Context(), 2)
	assert.NoError(t, err)

	// Create a dependency and check if it was successful
	err = issues_model.CreateIssueDependency(t.Context(), user1, issue1, issue2)
	assert.NoError(t, err)

	// Do it again to see if it will check if the dependency already exists
	err = issues_model.CreateIssueDependency(t.Context(), user1, issue1, issue2)
	assert.Error(t, err)
	assert.True(t, issues_model.IsErrDependencyExists(err))

	// Check for circular dependencies
	err = issues_model.CreateIssueDependency(t.Context(), user1, issue2, issue1)
	assert.Error(t, err)
	assert.True(t, issues_model.IsErrCircularDependency(err))

	_ = unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{Type: issues_model.CommentTypeAddDependency, PosterID: user1.ID, IssueID: issue1.ID})

	// Check if dependencies left is correct
	left, err := issues_model.IssueNoDependenciesLeft(t.Context(), issue1)
	assert.NoError(t, err)
	assert.False(t, left)

	// Close #2 and check again
	_, err = issues_model.CloseIssue(t.Context(), issue2, user1)
	assert.NoError(t, err)

	issue2Closed, err := issues_model.GetIssueByID(t.Context(), 2)
	assert.NoError(t, err)
	assert.True(t, issue2Closed.IsClosed)

	left, err = issues_model.IssueNoDependenciesLeft(t.Context(), issue1)
	assert.NoError(t, err)
	assert.True(t, left)

	// Test removing the dependency
	err = issues_model.RemoveIssueDependency(t.Context(), user1, issue1, issue2, issues_model.DependencyTypeBlockedBy)
	assert.NoError(t, err)

	_, err = issues_model.ReopenIssue(t.Context(), issue2, user1)
	assert.NoError(t, err)

	issue2Reopened, err := issues_model.GetIssueByID(t.Context(), 2)
	assert.NoError(t, err)
	assert.False(t, issue2Reopened.IsClosed)
}

func TestDependenciesPageInAFixedOrder(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 1})
	issue := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 1})

	// Issues created in the same second: only the ID can order them.
	var want []int64
	for i := range 5 {
		other := &issues_model.Issue{
			RepoID: issue.RepoID, Index: int64(1000 + i), PosterID: user.ID,
			Title: "same second", CreatedUnix: 1700000000,
		}
		_, err := db.GetEngine(t.Context()).NoAutoTime().Insert(other)
		assert.NoError(t, err)
		assert.NoError(t, issues_model.CreateIssueDependency(t.Context(), user, issue, other))
		assert.NoError(t, issues_model.CreateIssueDependency(t.Context(), user, other, unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 2})))
		want = append([]int64{other.ID}, want...)
	}

	var paged []int64
	for page := 1; page <= 3; page++ {
		deps, total, err := issue.BlockedByDependencies(t.Context(), db.ListOptions{Page: page, PageSize: 2})
		assert.NoError(t, err)
		assert.EqualValues(t, len(want), total)
		for _, dep := range deps {
			paged = append(paged, dep.Issue.ID)
		}
	}
	assert.Equal(t, want, paged)

	blocking, err := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 2}).BlockingDependencies(t.Context())
	assert.NoError(t, err)
	var ids []int64
	for _, dep := range blocking {
		ids = append(ids, dep.Issue.ID)
	}
	assert.Equal(t, want, ids)
}
