import { Pipe, PipeTransform } from '@angular/core';
import { IIdAndOptionalBriefAndOptionalDbo } from '@sneat/core';
import {
  IContactBrief,
  IContactDbo,
  contactTitle,
} from '@sneat/extension-contactus-contract';

export function getContactTitle(
  m: IIdAndOptionalBriefAndOptionalDbo<IContactBrief, IContactDbo>,
  shortTitle?: string,
): string {
  return contactTitle(m, {
    preferredTitle: shortTitle,
    fallback: 'MEMBER is UNDEFINED',
  });
}

@Pipe({
  name: 'contactTitle',
})
export class ContactTitlePipe implements PipeTransform {
  transform(
    m?: IIdAndOptionalBriefAndOptionalDbo<IContactBrief, IContactDbo>,
    shortTitle?: string,
  ): string {
    return m ? getContactTitle(m, shortTitle) : '';
  }
}
