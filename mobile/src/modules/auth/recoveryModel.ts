// Matches the API minimum in handleCompleteRecovery.
export const minimumPasswordLength = 8;

export function newPasswordProblem(password: string, confirmation: string): string | null {
	if (password.length < minimumPasswordLength) return `Password must be at least ${minimumPasswordLength} characters.`;
	if (password !== confirmation) return 'The passwords do not match.';
	return null;
}

// The API answers every recovery request the same way so the form cannot be
// used to discover which addresses have accounts.
export function recoveryRequestNotice(email: string) {
	return `If ${email} belongs to a verified account, check its email for a recovery link. Email delivery is not confirmed.`;
}

// What the API answers when the password is right but the email is unverified.
export const unverifiedEmailError = 'email verification required';

export function verificationRequestNotice(email: string) {
	return `If ${email} still needs verifying, check its email for the newest link. Links work for 30 minutes, and we send at most one a minute. Email delivery is not confirmed.`;
}
