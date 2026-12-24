import type { PricingMode } from '@/api/types';

export function formatCurrency(cents: number, currency: string) {
  return new Intl.NumberFormat([], { style: 'currency', currency: currency.toUpperCase() }).format(cents / 100);
}

export function pricingLabel(pricingMode: PricingMode, cents: number, currency: string) {
  return pricingMode === 'free' ? 'Free' : formatCurrency(cents, currency);
}
