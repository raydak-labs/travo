import type { Reroute } from '@sveltejs/kit/hooks';
import { hashPath, routeFor } from '$lib/router';

export const reroute: Reroute = ({ url }) => routeFor(hashPath(url.hash));
