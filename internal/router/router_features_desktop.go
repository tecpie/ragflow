//
//  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
//
//  Licensed under the Apache License, Version 2.0 (the "License");
//  you may not use this file except in compliance with the License.
//  You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
//  Unless required by applicable law or agreed to in writing, software
//  distributed under the License is distributed on an "AS IS" BASIS,
//  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
//  See the License for the specific language governing permissions and
//  limitations under the License.
//

//go:build desktop

package router

import "github.com/gin-gonic/gin"

// Desktop has no login page, remote data-source connectors, chat channels or
// workflow/agent endpoints. Keeping these helpers empty removes the feature
// routes from the desktop build without touching the server route table.
func registerUnauthenticatedFeatureRoutes(*gin.RouterGroup, *Router) {}
func registerPublicAgentRoutes(*gin.RouterGroup, *Router)            {}
func registerBetaWorkflowRoutes(*gin.RouterGroup, *Router)           {}
func registerWorkflowRoutes(v1 *gin.RouterGroup, r *Router) {
	RegisterAgentRoutes(v1.Group("/agents"), r.agentHandler)
}
func registerComponentRoute(*gin.RouterGroup, *Router)    {}
func registerConnectorRoutes(*gin.RouterGroup, *Router)   {}
func registerChatChannelRoutes(*gin.RouterGroup, *Router) {}

// Ontology retrieval, ABox browsing and model/action lifecycle routes.
// Desktop keeps these because the local desktop server still wires the
// ontology handlers and previously registered the same paths.
func registerOntologyRoutes(v1 *gin.RouterGroup, r *Router) {
	v1.POST("/retrieval/ontology", r.ontologyABoxRetrievalHandler.Retrieve)
	v1.POST("/compilation-templates/:template_id/ontology-fix", r.compilationTemplateGroupHandler.ApplyOntologyFix)

	v1.GET("/ontology-models", r.ontologyModelHandler.List)
	v1.GET("/ontology-models/:template_id/check", r.ontologyModelHandler.Check)
	v1.POST("/ontology-models/:template_id/review", r.ontologyModelHandler.SubmitForReview)
	v1.POST("/ontology-models/:template_id/publish", r.ontologyModelHandler.Publish)
	v1.POST("/ontology-models/:template_id/reject", r.ontologyModelHandler.Reject)
	v1.POST("/ontology-models/:template_id/retire", r.ontologyModelHandler.Retire)
	v1.GET("/ontology-models/:template_id/versions", r.ontologyModelHandler.ListVersions)
	v1.GET("/ontology-models/:template_id/versions/diff", r.ontologyModelHandler.VersionDiff)
	v1.GET("/ontology-models/:template_id/changes", r.ontologyModelHandler.Changes)
	v1.GET("/ontology-models/:template_id/datasets/:dataset_id/dismissals", r.ontologyModelHandler.ListDriftDismissals)
	v1.POST("/ontology-models/:template_id/datasets/:dataset_id/dismissals", r.ontologyModelHandler.DismissDriftFinding)
	v1.DELETE("/ontology-models/:template_id/datasets/:dataset_id/dismissals/:class_name", r.ontologyModelHandler.RestoreDriftFinding)
	v1.GET("/ontology-models/:template_id/datasets", r.ontologyModelHandler.Impact)
	v1.GET("/ontology-models/:template_id/insight", r.ontologyModelHandler.GetInsight)
	v1.POST("/ontology-models/:template_id/insight", r.ontologyModelHandler.RefreshInsight)
	v1.GET("/ontology-models/:template_id/contract", r.ontologyModelHandler.ExportContract)
	v1.GET("/ontology-models/:template_id/assertions/review", r.ontologyModelHandler.AssertionReviewQueue)
	v1.POST("/ontology-models/:template_id/assertions/review", r.ontologyModelHandler.DecideAssertions)

	v1.GET("/ontology-models/:template_id/actions", r.ontologyModelHandler.ListActions)
	v1.PATCH("/ontology-models/:template_id/actions/:action_id", r.ontologyModelHandler.UpdateAction)
	v1.POST("/ontology-models/:template_id/actions/:action_name/execute", r.ontologyModelHandler.ExecuteAction)
	v1.GET("/ontology-models/:template_id/action-bindings", r.ontologyModelHandler.ListBindings)
	v1.GET("/ontology-models/:template_id/mcp-endpoint", r.ontologyModelHandler.GetMCPEndpoints)
	v1.PUT("/ontology-models/:template_id/mcp-endpoint", r.ontologyModelHandler.UpdateMCPEndpoints)
	v1.GET("/ontology-models/:template_id/mcp-endpoint/tools", r.ontologyModelHandler.ListMCPEndpointTools)
	v1.PUT("/ontology-models/:template_id/action-bindings/:action_name", r.ontologyModelHandler.SaveBinding)
	v1.DELETE("/ontology-models/:template_id/action-bindings/:action_name", r.ontologyModelHandler.DeleteBinding)
	v1.GET("/ontology-models/:template_id/action-executions", r.ontologyModelHandler.ListExecutions)
	v1.GET("/ontology-models/:template_id/actions/:action_name/contract-edits", r.ontologyModelHandler.ListContractEdits)
	v1.POST("/ontology-models/:template_id/actions/backfill", r.ontologyModelHandler.BackfillActions)
}

func registerDatasetOntologyRoutes(datasets *gin.RouterGroup, r *Router) {
	datasets.GET("/:dataset_id/ontology/artifacts", r.datasetArtifactHandler.GetOntologyArtifacts)
	datasets.GET("/:dataset_id/ontology/graph", r.datasetArtifactHandler.GetOntologyGraph)
	datasets.GET("/:dataset_id/ontology/instances.jsonl", r.datasetArtifactHandler.ExportOntologyInstances)
}
