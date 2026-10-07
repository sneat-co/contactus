import { EnvironmentProviders, Provider } from '@angular/core';
import { provideSneatFirebase } from '@sneat/app';
import { ContactService, ContactusSpaceService } from '../services';
import { SneatAuthStateService, SneatUserService } from '@sneat/auth-core';
import { of } from 'rxjs';
import { ActivatedRoute } from '@angular/router';
import { ClassName } from '@sneat/ui';
import { SpaceComponentBaseParams } from '@sneat/space-components';
import {
  AnalyticsService,
  APP_INFO,
  LOGGER_FACTORY,
  NgModulePreloaderService,
} from '@sneat/core';
import { ErrorLogger } from '@sneat/core';
import { SpaceNavService, SpaceService } from '@sneat/space-services';
import { SneatApiService } from '@sneat/api';
import { NavController } from '@ionic/angular';

export const mockContactService = {
  watchContactById: vi.fn(() => of({})),
  removeSpaceMember: vi.fn(() => of({})),
  watchSpaceItemByIdWithSpaceRef: vi.fn(() => of({})),
};

export const mockContactusSpaceService = {
  watchContactBriefs: vi.fn(() => of([])),
  // SpaceModuleBaseComponent.onSpaceIdChanged() calls this on every space-id
  // change (space-module-base.component.ts), and ContactusSpaceService is the
  // SpaceModuleService any contactus page component gets. Without it,
  // MembersPageComponent's change-detection effect threw
  //   TypeError: this.spaceModuleService.watchSpaceModuleRecord is not a function
  // The throw was invisible before the drain added in this commit: the effect
  // ran after the test file had finished, so the error was lost at teardown
  // rather than attributed to the run. It emits { dbo } -- the base component
  // reads only that field.
  watchSpaceModuleRecord: vi.fn(() => of({ dbo: null })),
};

// Zoneless TestBed runs each fixture's ngOnInit (and the $spaceID effect it
// wires up) as soon as the fixture settles, which schedules
// SpaceBaseComponent's subscribeForSpaceChanges() a tick later. Under the old
// zone.js setup that path never ran in these specs (nothing forced an initial
// CD pass), so the mock never needed a watchSpace(); now it does.
export const mockSpaceService = {
  watchSpace: vi.fn(() => of({})),
};

export const mockSneatUserService = {
  user$: of({}),
  userState: of({}),
  userChanged: of(undefined),
  currentUserID: undefined,
};

export const mockSneatApiService = {
  post: vi.fn(() => of({})),
  get: vi.fn(() => of({})),
  put: vi.fn(() => of({})),
  delete: vi.fn(() => of({})),
};

export function provideContactusMocks(): (Provider | EnvironmentProviders)[] {
  return [
    { provide: ClassName, useValue: 'TestComponent' },
    { provide: ContactService, useValue: mockContactService },
    { provide: ContactusSpaceService, useValue: mockContactusSpaceService },
    { provide: SneatUserService, useValue: mockSneatUserService },
    { provide: SneatApiService, useValue: mockSneatApiService },
    {
      provide: ActivatedRoute,
      useValue: {
        paramMap: of({ get: () => null }),
        queryParamMap: of({ get: () => null }),
        queryParams: of({}),
        params: of({}),
        snapshot: {
          paramMap: { get: () => null },
          queryParamMap: { get: () => null },
        },
      },
    },
    {
      provide: APP_INFO,
      useValue: { appId: 'contactus', appTitle: 'ContactUs' },
    },
    { provide: LOGGER_FACTORY, useValue: { getLogger: () => console } },
    {
      provide: ErrorLogger,
      useValue: { logError: vi.fn(), logErrorHandler: () => vi.fn() },
    },
    { provide: AnalyticsService, useValue: { logEvent: vi.fn() } },
    {
      provide: SpaceNavService,
      useValue: { navigateForwardToSpacePage: vi.fn() },
    },
    { provide: NgModulePreloaderService, useValue: { preload: vi.fn() } },
    { provide: SpaceService, useValue: mockSpaceService },
    {
      provide: SneatAuthStateService,
      useValue: {
        authState: of({ status: 'notAuthenticated' }),
        authStatus: of('notAuthenticated'),
        authUser: of(null),
        createUserWithEmailAndPassword: vi.fn(),
        signInWithEmailAndPassword: vi.fn(),
      },
    },
    { provide: NavController, useValue: {} },
    provideSneatFirebase({
      projectId: 'contactus-unit-test',
      apiKey: 'test-key',
      appId: 'test-app',
    }),
    SpaceComponentBaseParams,
  ];
}
