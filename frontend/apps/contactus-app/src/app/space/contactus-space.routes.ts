import { Route } from '@angular/router';
import { contactusRoutes } from '@sneat/extension-contactus';
import { SpaceComponentBaseParams } from '@sneat/space-components';
import { ContactusSpaceMenuComponent } from './contactus-space-menu.component';

// Thin, contactus-only space shell. It provides SpaceComponentBaseParams (which
// resolves the active space from the :spaceType/:spaceID route params) to all
// children, then mounts ONLY the contactus routes — unlike sneat-app's
// @sneat/space-pages, which bundles every extension. This keeps contactus.app
// decoupled while reusing the published @sneat/space-components context wiring.
//
// contactusRoutes is exported by the host-facing runtime (not the reusable UI
// package): the app is the composition root allowed to consume layer:runtime.
export const contactusSpaceRoutes: Route[] = [
  {
    path: '',
    providers: [SpaceComponentBaseParams],
    children: [
      {
        // contactus-specific side menu (space selector + Contacts/Members)
        // instead of the generic SpaceMenuComponent, which hardcodes every
        // sneat-app extension — none of which exist here.
        path: '',
        component: ContactusSpaceMenuComponent,
        outlet: 'menu',
      },
      {
        path: '',
        pathMatch: 'full',
        redirectTo: 'contacts',
      },
      ...contactusRoutes,
    ],
  },
];
