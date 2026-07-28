package flagship_flag_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/cloudflare/cloudflare-go/v7"
	"github.com/cloudflare/cloudflare-go/v7/flagship"
	"github.com/cloudflare/terraform-provider-cloudflare/internal/acctest"
	"github.com/cloudflare/terraform-provider-cloudflare/internal/consts"
	"github.com/cloudflare/terraform-provider-cloudflare/internal/utils"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	flagshipAppResourceName  = "cloudflare_flagship_app.test"
	flagshipFlagResourceName = "cloudflare_flagship_flag.test"
)

func TestMain(m *testing.M) {
	resource.TestMain(m)
}

func init() {
	resource.AddTestSweepers("cloudflare_flagship_flag", &resource.Sweeper{
		Name: "cloudflare_flagship_flag",
		F:    testSweepCloudflareFlagshipApps,
	})
}

func testSweepCloudflareFlagshipApps(_ string) error {
	ctx := context.Background()
	client := acctest.SharedClient()
	accountID := os.Getenv("CLOUDFLARE_ACCOUNT_ID")
	var sweepErrors []error

	if accountID == "" {
		tflog.Info(ctx, "Skipping Flagship flag sweep: CLOUDFLARE_ACCOUNT_ID not set")
		return nil
	}

	apps := client.Flagship.Apps.ListAutoPaging(ctx, flagship.AppListParams{
		AccountID: cloudflare.F(accountID),
	})
	for apps.Next() {
		app := apps.Current()
		if !utils.ShouldSweepResource(app.Name) {
			continue
		}

		tflog.Info(ctx, fmt.Sprintf("Deleting Flagship test app: %s (%s) (account: %s)", app.Name, app.ID, accountID))
		_, err := client.Flagship.Apps.Delete(ctx, app.ID, flagship.AppDeleteParams{
			AccountID: cloudflare.F(accountID),
		})
		if err != nil {
			tflog.Error(ctx, fmt.Sprintf("Failed to delete Flagship test app %s (%s): %s", app.Name, app.ID, err))
			sweepErrors = append(sweepErrors, fmt.Errorf("failed to delete Flagship test app %s (%s): %w", app.Name, app.ID, err))
			continue
		}
		tflog.Info(ctx, fmt.Sprintf("Deleted Flagship test app: %s (%s)", app.Name, app.ID))
	}

	if err := apps.Err(); err != nil {
		sweepErrors = append(sweepErrors, fmt.Errorf("failed to list Flagship apps: %w", err))
	}

	return errors.Join(sweepErrors...)
}

func TestAccCloudflareFlagshipFlag_Basic(t *testing.T) {
	accountID := os.Getenv("CLOUDFLARE_ACCOUNT_ID")
	appName := utils.GenerateRandomResourceName()
	flagKey := utils.GenerateRandomResourceName()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.TestAccPreCheck(t)
			acctest.TestAccPreCheck_AccountID(t)
		},
		ProtoV6ProviderFactories: acctest.TestAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckCloudflareFlagshipFlagDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccCloudflareFlagshipFlagConfig(accountID, appName, flagKey, "before", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(flagshipFlagResourceName, plancheck.ResourceActionCreate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						flagshipFlagResourceName,
						tfjsonpath.New("account_id"),
						knownvalue.StringExact(accountID),
					),
					statecheck.ExpectKnownValue(flagshipFlagResourceName, tfjsonpath.New("key"), knownvalue.StringExact(flagKey)),
					statecheck.ExpectKnownValue(flagshipFlagResourceName, tfjsonpath.New("id"), knownvalue.StringExact(flagKey)),
					statecheck.ExpectKnownValue(
						flagshipFlagResourceName,
						tfjsonpath.New("description"),
						knownvalue.StringExact("before"),
					),
					statecheck.ExpectKnownValue(flagshipFlagResourceName, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
				},
				Check: resource.TestCheckResourceAttrPair(
					flagshipFlagResourceName,
					"app_id",
					flagshipAppResourceName,
					"id",
				),
			},
			{
				Config: testAccCloudflareFlagshipFlagConfig(accountID, appName, flagKey, "after", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(flagshipFlagResourceName, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(flagshipFlagResourceName, tfjsonpath.New("key"), knownvalue.StringExact(flagKey)),
					statecheck.ExpectKnownValue(flagshipFlagResourceName, tfjsonpath.New("id"), knownvalue.StringExact(flagKey)),
					statecheck.ExpectKnownValue(
						flagshipFlagResourceName,
						tfjsonpath.New("description"),
						knownvalue.StringExact("after"),
					),
					statecheck.ExpectKnownValue(flagshipFlagResourceName, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
				},
			},
			{
				ResourceName:      flagshipFlagResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					appID := s.RootModule().Resources[flagshipAppResourceName].Primary.ID
					return fmt.Sprintf("%s/%s/%s", accountID, appID, flagKey), nil
				},
			},
		},
	})
}

func testAccCheckCloudflareFlagshipFlagDestroy(s *terraform.State) error {
	client := acctest.SharedClient()

	for _, rs := range s.RootModule().Resources {
		switch rs.Type {
		case "cloudflare_flagship_flag":
			accountID := rs.Primary.Attributes[consts.AccountIDSchemaKey]
			appID := rs.Primary.Attributes["app_id"]
			flagKey := rs.Primary.Attributes["key"]
			_, err := client.Flagship.Apps.Flags.Get(
				context.Background(),
				appID,
				flagKey,
				flagship.AppFlagGetParams{AccountID: cloudflare.F(accountID)},
			)
			if err == nil {
				return fmt.Errorf("Flagship flag %s still exists in app %s", flagKey, appID)
			}
			var apiErr *cloudflare.Error
			if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
				return fmt.Errorf("error checking if Flagship flag %s was destroyed: %w", flagKey, err)
			}
		case "cloudflare_flagship_app":
			accountID := rs.Primary.Attributes[consts.AccountIDSchemaKey]
			_, err := client.Flagship.Apps.Get(
				context.Background(),
				rs.Primary.ID,
				flagship.AppGetParams{AccountID: cloudflare.F(accountID)},
			)
			if err == nil {
				return fmt.Errorf("Flagship app %s still exists", rs.Primary.ID)
			}
			var apiErr *cloudflare.Error
			if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
				return fmt.Errorf("error checking if Flagship app %s was destroyed: %w", rs.Primary.ID, err)
			}
		}
	}

	return nil
}

func testAccCloudflareFlagshipFlagConfig(accountID, appName, flagKey, description string, enabled bool) string {
	return acctest.LoadTestCase("flagshipflagbasic.tf", accountID, appName, flagKey, description, enabled)
}
