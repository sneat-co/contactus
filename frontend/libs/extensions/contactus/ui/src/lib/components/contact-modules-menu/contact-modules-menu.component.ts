import { Component, ChangeDetectionStrategy, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  IonButton,
  IonButtons,
  IonIcon,
  IonItem,
  IonLabel,
} from '@ionic/angular';
import { defaultFamilyMemberExtensions, ISneatExtension } from '@sneat/core';
import { IContactWithBrief } from '@sneat/extension-contactus-contract';
import { WithSpaceInput } from '@sneat/space-services';
import { ClassName } from '@sneat/ui';

@Component({
  selector: 'sneat-contact-modules-menu',
  templateUrl: 'contact-modules-menu.component.html',
  imports: [RouterLink, IonItem, IonLabel, IonButtons, IonButton, IonIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [{ provide: ClassName, useValue: 'ContactModulesMenuComponent' }],
})
export class ContactModulesMenuComponent extends WithSpaceInput {
  public readonly contact = input.required<IContactWithBrief | undefined>();

  public readonly extensions = defaultFamilyMemberExtensions;

  protected goExt(ext: ISneatExtension): void {
    console.warn('not implemented go()', ext);
  }

  protected goNew(event: Event, ext: ISneatExtension): void {
    console.warn('not implemented goNew()', ext);
  }
}
