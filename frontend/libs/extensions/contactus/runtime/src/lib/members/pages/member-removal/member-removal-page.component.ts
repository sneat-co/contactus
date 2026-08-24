import { Component, inject, ChangeDetectionStrategy } from '@angular/core';
import { NavController } from '@ionic/angular';
import { ContactService } from '../../../services';
import { MemberBasePage } from '../member-base-page';

@Component({
  selector: 'sneat-member-removal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './member-removal-page.component.html',
})
export class MemberRemovalPageComponent extends MemberBasePage {
  private readonly navCtrl = inject(NavController);

  constructor() {
    super(inject(ContactService));
  }

  cancelMemberRemoval(): void {
    this.navCtrl.back();
  }

  removeMember(): void {
    this.errorLogger.logError(new Error('Not implemented yet'));
  }
}
