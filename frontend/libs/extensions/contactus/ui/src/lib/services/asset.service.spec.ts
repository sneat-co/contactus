import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { provideSneatFirebase } from '@sneat/app';
import { ISpaceContext } from '@sneat/space-models';
import { of } from 'rxjs';
import { firstValueFrom } from 'rxjs';
import { AssetService } from './asset.service';

describe('AssetService (contactus UI in-repo seam)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    TestBed.configureTestingModule({
      providers: [
        AssetService,
        provideSneatFirebase({
          projectId: 'contactus-unit-test',
          apiKey: 'test-key',
          appId: 'test-app',
        }),
        {
          provide: SneatApiService,
          useValue: { post: vi.fn(), get: vi.fn(), delete: vi.fn() },
        },
      ],
    });
  });

  it('should be created against the assetus module collection', () => {
    const service = TestBed.inject(AssetService);
    expect(service).toBeTruthy();
    // Constructed off ModuleSpaceItemService('assetus', 'assets') — the legacy
    // module path that the published AssetService also used.
    expect(service.moduleID).toBe('assetus');
    expect(service.collectionName).toBe('assets');
  });

  describe('watchAssetByID', () => {
    it('delegates to watchSpaceItemByIdWithSpaceRef and emits the IAssetContext', async () => {
      const service = TestBed.inject(AssetService);
      const space: ISpaceContext = { id: 'space1' };
      const emitted = { id: 'asset1', space, dbo: { name: 'My car' } };
      const watchSpy = vi
        .spyOn(service, 'watchSpaceItemByIdWithSpaceRef')
        .mockReturnValue(of(emitted) as never);

      const result = await firstValueFrom(
        service.watchAssetByID(space, 'asset1'),
      );

      expect(watchSpy).toHaveBeenCalledWith(space, 'asset1');
      expect(result).toEqual(emitted);
    });

    it('throws when the space has no id', () => {
      const service = TestBed.inject(AssetService);
      expect(() =>
        service.watchAssetByID({ id: '' } as ISpaceContext, 'asset1'),
      ).toThrow('spaceID is required');
    });
  });
});
