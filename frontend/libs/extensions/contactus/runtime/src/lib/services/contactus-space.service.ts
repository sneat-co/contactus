import { Injectable, Injector, inject } from '@angular/core';
import {
  IContactBrief,
  IContactusSpaceDbo,
} from '@sneat/extension-contactus-contract';
import { SpaceModuleService } from '@sneat/space-services';

@Injectable()
export class ContactusSpaceService extends SpaceModuleService<IContactusSpaceDbo> {
  public constructor() {
    const injector = inject(Injector);
    super(injector, 'contactus');
  }

  public readonly watchContactBriefs = (spaceID: string) => {
    // console.log(`ContactusSpaceService.watchContactBriefs(${spaceID})`);
    return this.watchBriefs<IContactBrief>(
      spaceID,
      (dto) => dto?.contacts || {},
    );
  };
}
