package app

import (
	"context"
	"errors"
	"net/http"

	"github.com/stripe/stripe-go/v85"
)

func (p *stripePaymentProvider) CreateAccount(ctx context.Context, req paymentAccountRequest) (string, error) {
	// The organizer has a full Stripe account of their own: Stripe takes its fees
	// from them and covers balances they cannot repay. Stripe allows this setup
	// with direct charges only, and it cannot change after the account is opened.
	params := &stripe.V2CoreAccountCreateParams{
		DisplayName: stripe.String(req.DisplayName),
		Dashboard:   stripe.String(string(stripe.V2CoreAccountDashboardFull)),
		Identity:    &stripe.V2CoreAccountCreateIdentityParams{Country: stripe.String(req.Country)},
		Defaults: &stripe.V2CoreAccountCreateDefaultsParams{
			Responsibilities: &stripe.V2CoreAccountCreateDefaultsResponsibilitiesParams{
				FeesCollector:   stripe.String(string(stripe.V2CoreAccountDefaultsResponsibilitiesFeesCollectorStripe)),
				LossesCollector: stripe.String(string(stripe.V2CoreAccountDefaultsResponsibilitiesLossesCollectorStripe)),
			},
		},
		Configuration: &stripe.V2CoreAccountCreateConfigurationParams{
			Merchant: &stripe.V2CoreAccountCreateConfigurationMerchantParams{
				Capabilities: &stripe.V2CoreAccountCreateConfigurationMerchantCapabilitiesParams{
					CardPayments: &stripe.V2CoreAccountCreateConfigurationMerchantCapabilitiesCardPaymentsParams{Requested: stripe.Bool(true)},
				},
			},
		},
	}
	params.SetIdempotencyKey(req.IdempotencyKey)
	account, err := p.client.V2CoreAccounts.Create(ctx, params)
	if err != nil {
		if stripeErrorStatus(err) == http.StatusBadRequest {
			return "", errAccountRefused
		}
		return "", err
	}
	return account.ID, nil
}

func (p *stripePaymentProvider) AccountSetupURL(ctx context.Context, accountID, returnURL, expiredURL string) (string, error) {
	link, err := p.client.V2CoreAccountLinks.Create(ctx, &stripe.V2CoreAccountLinkCreateParams{
		Account: stripe.String(accountID),
		UseCase: &stripe.V2CoreAccountLinkCreateUseCaseParams{
			Type: stripe.String(string(stripe.V2CoreAccountLinkUseCaseTypeAccountOnboarding)),
			AccountOnboarding: &stripe.V2CoreAccountLinkCreateUseCaseAccountOnboardingParams{
				Configurations: []*string{stripe.String(string(stripe.V2CoreAccountLinkUseCaseAccountOnboardingConfigurationMerchant))},
				ReturnURL:      stripe.String(returnURL),
				RefreshURL:     stripe.String(expiredURL),
			},
		},
	})
	if err != nil {
		return "", stripeAccountError(err)
	}
	return link.URL, nil
}

func (p *stripePaymentProvider) AccountStatus(ctx context.Context, accountID string) (paymentAccountStatus, error) {
	account, err := p.client.V2CoreAccounts.Retrieve(ctx, accountID, &stripe.V2CoreAccountRetrieveParams{
		Include: []*string{stripe.String("configuration.merchant")},
	})
	if err != nil {
		return "", stripeAccountError(err)
	}
	return statusOfStripeAccount(account), nil
}

func statusOfStripeAccount(account *stripe.V2CoreAccount) paymentAccountStatus {
	if account.Closed {
		return accountDisconnected
	}
	if account.Configuration == nil || account.Configuration.Merchant == nil || account.Configuration.Merchant.Capabilities == nil || account.Configuration.Merchant.Capabilities.CardPayments == nil {
		return accountBlocked
	}
	cards := account.Configuration.Merchant.Capabilities.CardPayments
	if cards.Status == stripe.V2CoreAccountConfigurationMerchantCapabilitiesCardPaymentsStatusActive {
		return accountReady
	}
	status := accountBlocked
	if cards.Status == stripe.V2CoreAccountConfigurationMerchantCapabilitiesCardPaymentsStatusPending {
		status = accountChecking
	}
	for _, detail := range cards.StatusDetails {
		if detail.Resolution == stripe.V2CoreAccountConfigurationMerchantCapabilitiesCardPaymentsStatusDetailResolutionProvideInfo {
			return accountNeedsDetails
		}
		switch detail.Code {
		case stripe.V2CoreAccountConfigurationMerchantCapabilitiesCardPaymentsStatusDetailCodeDeterminingStatus,
			stripe.V2CoreAccountConfigurationMerchantCapabilitiesCardPaymentsStatusDetailCodeRequirementsPendingVerification:
			status = accountChecking
		}
	}
	return status
}

// stripeAccountError tells an account this app may no longer use from a request
// that merely failed. Stripe answers both a closed and a disconnected account
// with "forbidden".
func stripeAccountError(err error) error {
	switch stripeErrorStatus(err) {
	case http.StatusForbidden, http.StatusNotFound:
		return errAccountGone
	default:
		return err
	}
}

// stripeChargeError does the same for a checkout on accountID. Stripe names the
// reason here, so a key without the right permission is not mistaken for it.
func stripeChargeError(accountID string, err error) error {
	var refused *stripe.Error
	if accountID != "" && errors.As(err, &refused) && refused.Code == stripe.ErrorCodeAccountInvalid {
		return errAccountGone
	}
	return err
}

// onAccount makes a request on an organizer's account instead of the platform's.
func onAccount(params *stripe.Params, accountID string) {
	if accountID != "" {
		params.SetStripeAccount(accountID)
	}
}

// stripeErrorStatus returns the HTTP status of Stripe's answer, or 0 when there
// was none. Stripe's newer endpoints report errors with a type of their own.
func stripeErrorStatus(err error) int {
	var v1 *stripe.Error
	if errors.As(err, &v1) {
		return v1.HTTPStatusCode
	}
	var v2 *stripe.V2RawError
	if errors.As(err, &v2) {
		return v2.HTTPStatusCode
	}
	return 0
}
