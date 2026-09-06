import { TestBed } from '@angular/core/testing';
import { provideSneatFirebase } from '@sneat/app';
import { ContactusSpaceService } from './contactus-space.service';

describe('ContactusSpaceService', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({
      providers: [
        ContactusSpaceService,
        provideSneatFirebase({
          projectId: 'contactus-unit-test',
          apiKey: 'test-key',
          appId: 'test-app',
        }),
      ],
    }),
  );

  it('should be created', () => {
    expect(TestBed.inject(ContactusSpaceService)).toBeTruthy();
  });
});
