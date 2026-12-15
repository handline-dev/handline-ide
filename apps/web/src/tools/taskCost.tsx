// What a task cost, as its amount.
import { APP_LOCALE } from '@handline/app-core/shared';

export const usd = (n: number) => `$${n < 100 ? n.toFixed(2) : Math.round(n).toLocaleString(APP_LOCALE)}`;
