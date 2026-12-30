// Copyright 2026 The Casdoor Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package edition

import (
	"fmt"

	"github.com/casdoor/casdoor/conf"
)

const (
	Community  = "Community"
	Commercial = "Commercial"
	Enterprise = "Enterprise"
)

// The feature names that core code passes to Require. This build never enables them.
const (
	FeatureExclusiveSignin  = "Exclusive sign-in"
	FeatureInactiveTimeout  = "Inactivity timeout"
	FeatureMobileOneClick   = "Mobile one-click login"
	FeatureIdJag            = "ID-JAG"
	FeatureMcpGateway       = "MCP gateway"
	FeatureKeycloakSyncer   = "Keycloak syncer"
	FeatureMultipleSyncers  = "More than one syncer"
	FeatureSecurityPolicy   = "Security policy"
	FeatureKeyRotation      = "Signing key rotation"
	FeaturePushMfa          = "Push notification MFA"
	FeaturePaidIntegrations = "Paid integrations"
	FeatureTracing          = "OpenTelemetry tracing"
	FeatureAbac             = "Attribute-based access control (ABAC)"
	FeatureGuomi            = "Chinese SM cryptographic algorithms"
	FeatureSiemFormats      = "CEF and LEEF audit log formats"
	FeatureAdminSeparation  = "Three-admin separation"
	FeatureTamperProofLogs  = "Tamper-proof audit records"
	FeatureFieldEncryption  = "Encrypted personal fields"
	FeatureSod              = "Separation of duties"
	FeatureConsentLog       = "Consent log"
	FeatureGovernance       = "Account governance"
	FeatureComplianceReport = "MLPS compliance checklist"
	FeatureSecurityOverview = "Security dashboard and reports"
	FeatureOtpTokenImport   = "Hardware OTP token import"
	FeaturePluginIdp        = "Identity provider plugins"
	FeatureFormFill         = "Form autofill"
	FeatureHsm              = "Hardware security module"
	FeatureCertLogin        = "Certificate and UKey login"
	FeaturePam              = "Privileged account management"
	FeatureAccessReview     = "Access reviews"
	FeatureDelegatedAdmin   = "Delegated administration"
	FeatureMcpApproval      = "MCP tool call approval"
	FeatureMcpManagement    = "MCP management tools"
	FeatureMcpRollback      = "Rollback of agent changes"
	FeatureScimProvisioning = "SCIM provisioning"
	FeatureDbProvisioning   = "Provisioning to legacy databases"
	FeatureTrustedOrg       = "Trusted organizations"
	FeatureAdaptiveRisk     = "Adaptive risk policy"
	FeatureCloudSignin      = "Casdoor Cloud console sign-in"
	FeaturePqcMigration     = "Post-quantum key migration"
	FeatureCryptoPolicy     = "CNSA 2.0 crypto policy"
	FeatureCustomFooter     = "Custom footer"
	FeatureCluster          = "High-availability cluster"
	FeaturePortal           = "Workbench portal"
)

const (
	KindOnPremise = "OnPremise"
	KindSaaS      = "SaaS"
)

// LicenseInfo is kept for API compatibility with the Community-only console.
// No licence details are stored or returned by this build.
type LicenseInfo struct {
	Edition  string `json:"edition"`
	Licensee string `json:"licensee,omitempty"`
}

type RequiredError struct {
	Edition string
	Feature string
}

func (e *RequiredError) Error() string {
	return fmt.Sprintf("%s is not available in this Community-only build", e.Feature)
}

func init() {
	conf.SetEditionGetter(Get)
	conf.SetHideUpgradesGetter(HidesUpgrades)
	conf.SetUpgradeUrlGetter(UpgradeUrl)
	conf.SetCustomFooterGetter(AllowsCustomFooter)
}

func Get() string {
	return Community
}

func GetLicenseText() string {
	return ""
}

func GetLicenseIdentity() (string, string) {
	return "", ""
}

func Has(level string) bool {
	return level == Community
}

func HidesUpgrades() bool {
	return true
}

func UpgradeUrl() string {
	return ""
}

func GetFeatures() []string {
	return nil
}

func Allows(level string, feature string) bool {
	return level == Community
}

func AllowsCustomFooter() bool {
	return false
}

func Require(level string, feature string) error {
	if Allows(level, feature) {
		return nil
	}
	return &RequiredError{Edition: level, Feature: feature}
}

func GetLicenseInfo() *LicenseInfo {
	return &LicenseInfo{Edition: Community}
}

// SetStoredLicense is kept as a no-op so old data and callers cannot enable a licence.
func SetStoredLicense(text string) {}

// VerifySigned is kept for the dormant commercial packages; onboarding tickets are never accepted in this build.
func VerifySigned(text string) ([]byte, error) {
	return nil, fmt.Errorf("commercial licensing is disabled in this build")
}
